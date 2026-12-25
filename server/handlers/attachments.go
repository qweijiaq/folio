package handlers

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"folio/server/models"

	"github.com/gin-gonic/gin"
)

var allowedAttachmentExts = map[string]bool{
	".pdf": true, ".doc": true, ".docx": true, ".xls": true, ".xlsx": true,
	".ppt": true, ".pptx": true, ".txt": true, ".md": true, ".csv": true,
	".json": true, ".zip": true, ".rar": true, ".7z": true, ".tar": true,
	".gz": true, ".epub": true, ".png": true, ".jpg": true, ".jpeg": true,
	".gif": true, ".webp": true, ".mp3": true, ".m4a": true, ".wav": true,
	".mp4": true, ".webm": true,
}

// isHTTPURL 判断字符串是否为 http 或 https 链接。
func isHTTPURL(value string) bool {
	return strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://")
}

// normalizeAttachments 清理并校验附件列表，限制数量与字段长度。
func normalizeAttachments(items []models.Attachment) ([]models.Attachment, error) {
	if len(items) > 12 {
		return nil, fmt.Errorf("最多添加 12 个附件")
	}
	out := make([]models.Attachment, 0, len(items))
	for _, item := range items {
		kind := strings.ToLower(strings.TrimSpace(item.Kind))
		if kind == "" {
			kind = "file"
		}
		if kind != "file" && kind != "link" {
			return nil, fmt.Errorf("附件类型不正确")
		}
		title := strings.TrimSpace(item.Title)
		if title == "" {
			return nil, fmt.Errorf("附件名称不能为空")
		}
		if runeLen(title) > 120 {
			return nil, fmt.Errorf("附件名称最多 120 个字符")
		}
		url := strings.TrimSpace(item.URL)
		if kind == "link" {
			if !isHTTPURL(url) {
				return nil, fmt.Errorf("附件链接需要以 http:// 或 https:// 开头")
			}
			out = append(out, models.Attachment{Kind: kind, Title: title, URL: url})
			continue
		}
		if !strings.HasPrefix(url, "/uploads/") && !isHTTPURL(url) {
			return nil, fmt.Errorf("附件地址不正确")
		}
		size := item.Size
		if size < 0 {
			size = 0
		}
		out = append(out, models.Attachment{
			Kind:  kind,
			Title: title,
			URL:   url,
			Size:  size,
			MIME:  strings.TrimSpace(item.MIME),
		})
	}
	return out, nil
}

// sameAttachments 判断两组附件是否完全一致。
func sameAttachments(a, b []models.Attachment) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// 云端进度只发给上传者。每秒最多推送四次常规更新，避免挤占私信队列。
func (a *API) attachmentProgress(userID uint, id string) func(int64, int64) {
	if a.Hub == nil || id == "" || len(id) > 64 {
		return nil
	}
	var mu sync.Mutex
	var last time.Time
	return func(total, sent int64) {
		if total <= 0 {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if sent < total && time.Since(last) < 250*time.Millisecond {
			return
		}
		last = time.Now()
		a.Hub.send([]uint{userID}, gin.H{"type": "attachment.progress", "id": id, "total": total, "sent": sent})
	}
}

// AttachmentUpload 上传一个通用附件。文件和图片共用同一套存储，
// 但附件只把 URL 和展示信息随文档保存，不单独落一张附件表。
func (a *API) AttachmentUpload(c *gin.Context) {
	started := time.Now()
	mb := a.Cfg.AttachmentLimitMB()
	// 大附件由 multipart 暂存到磁盘，请求结束后由 net/http 清理。
	if err := c.Request.ParseMultipartForm(4 << 20); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			fail(c, http.StatusRequestEntityTooLarge, fmt.Sprintf("附件不能超过 %dMB", mb))
		} else {
			bad(c, "无法读取附件，请重新选择文件")
		}
		return
	}
	fileHeader, err := c.FormFile("file")
	if err != nil {
		bad(c, "请选择附件文件")
		return
	}
	maxBytes := int64(mb) * 1024 * 1024
	if fileHeader.Size <= 0 {
		bad(c, "附件文件为空")
		return
	}
	if fileHeader.Size > maxBytes {
		bad(c, fmt.Sprintf("附件不能超过 %dMB", mb))
		return
	}
	ext := strings.ToLower(filepath.Ext(fileHeader.Filename))
	if !allowedAttachmentExts[ext] {
		bad(c, "不支持这种附件格式")
		return
	}
	file, err := fileHeader.Open()
	if err != nil {
		fail(c, http.StatusBadRequest, "读取附件失败")
		return
	}
	defer file.Close()
	user := currentUser(c)
	if ok, retry := a.Limiter.Allow(userRateKey("attachment", user.ID), 20, 10*time.Minute); !ok {
		tooMany(c, retry)
		return
	}

	received := time.Now()
	digest := sha256.New()
	size, err := io.Copy(digest, file)
	if err != nil || size != fileHeader.Size {
		bad(c, "读取附件失败")
		return
	}
	var sample [512]byte
	n, err := file.ReadAt(sample[:], 0)
	if err != nil && err != io.EOF {
		bad(c, "读取附件失败")
		return
	}
	hash := hex.EncodeToString(digest.Sum(nil))
	relPath := fmt.Sprintf("attachments/%s/%s%s", time.Now().Format("2006/01"), hash[:24], ext)
	mimeType := http.DetectContentType(sample[:n])
	if mimeType == "application/octet-stream" {
		if byExt := mime.TypeByExtension(ext); byExt != "" {
			mimeType = byExt
		}
	}
	progress := a.attachmentProgress(user.ID, c.GetHeader("X-Upload-ID"))
	saving := time.Now()
	object, err := a.Storage.PutReader(c.Request.Context(), relPath, io.NewSectionReader(file, 0, size), size, mimeType, progress)
	if time.Since(started) >= 5*time.Second {
		log.Printf("attachment bytes=%d receive=%s prepare=%s storage=%s success=%t", size, received.Sub(started).Round(time.Millisecond), saving.Sub(received).Round(time.Millisecond), time.Since(saving).Round(time.Millisecond), err == nil)
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "保存附件失败")
		return
	}
	title := safeImageName(fileHeader.Filename, ext)
	a.logAction(c, "上传附件", "attachment", 0, title)
	c.JSON(http.StatusCreated, gin.H{
		"attachment": models.Attachment{
			Kind:  "file",
			Title: title,
			URL:   object.URL,
			Size:  size,
			MIME:  mimeType,
		},
	})
}

// AdminAttachments 按所属内容分页，只返回有编辑权限的内容及附件元数据。
// 文件地址由原文加载，管理清单不另设下载通道。
func (a *API) AdminAttachments(c *gin.Context) {
	user := currentUser(c)
	page, size := pageParams(c)
	q := a.DB.Model(&models.Document{}).Where("kind IN ? AND attachments IS NOT NULL AND attachments NOT IN ?", models.CoreKinds(), []string{"", "[]", "null"})
	if !isSuperAdmin(user) {
		q = q.Where("author_id = ?", user.ID)
	}
	if text := trim(c.Query("q")); text != "" {
		q = q.Where("title LIKE ? ESCAPE '!'", likePattern(text))
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		fail(c, 500, "读取附件失败")
		return
	}
	var rows []models.Document
	if err := q.Select("id, kind, title, status, attachments").Order("updated_at DESC, id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		fail(c, 500, "读取附件失败")
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, d := range rows {
		files := make([]gin.H, 0, len(d.Attachments))
		for _, v := range d.Attachments {
			files = append(files, gin.H{"title": v.Title, "kind": v.Kind, "size": v.Size})
		}
		items = append(items, gin.H{"id": d.ID, "kind": d.Kind, "title": d.Title, "status": d.Status, "files": files})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page, "pageSize": size})
}
