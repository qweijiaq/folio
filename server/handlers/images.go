package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var allowedImageTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/gif":  ".gif",
	"image/webp": ".webp",
}

// imageURL 将图片存储路径转换为公开地址。
func imageURL(path string) string {
	return "/uploads/" + strings.TrimLeft(filepath.ToSlash(path), "/")
}

// imageURLFor 按图片所属存储生成访问地址。
func (a *API) imageURLFor(img models.Image) string {
	if img.Provider == "qiniu" {
		if a.Storage.QiniuConfigured() {
			return a.Storage.For("qiniu").URL(img.Path)
		}
		return img.URL
	}
	if img.URL != "" {
		return img.URL
	}
	return imageURL(img.Path)
}

// imagePayload 组装图片对外返回字段。
func (a *API) imagePayload(img models.Image) gin.H {
	provider := img.Provider
	if provider == "" {
		provider = "local"
	}
	return gin.H{
		"id":        img.ID,
		"url":       a.imageURLFor(img),
		"provider":  provider,
		"filename":  img.Filename,
		"mime":      img.MIME,
		"size":      img.Size,
		"createdAt": img.CreatedAt,
		"user":      toBrief(img.User),
	}
}

// safeImageName 生成不含路径字符的安全图片文件名。
func safeImageName(name, ext string) string {
	name = strings.TrimSpace(filepath.Base(name))
	if name == "" || name == "." {
		name = "image" + ext
	}
	if utf8.RuneCountInString(name) > 120 {
		name = string([]rune(name)[:120])
	}
	return name
}

// ImageUpload 校验并保存上传的图片。
func (a *API) ImageUpload(c *gin.Context) {
	fileHeader, err := c.FormFile("file")
	if err != nil {
		fileHeader, err = c.FormFile("image")
	}
	if err != nil {
		bad(c, "请选择图片文件")
		return
	}
	maxBytes := int64(a.Cfg.MaxUploadMB) * 1024 * 1024
	if fileHeader.Size <= 0 {
		bad(c, "图片文件为空")
		return
	}
	if fileHeader.Size > maxBytes {
		bad(c, fmt.Sprintf("图片不能超过 %dMB", a.Cfg.MaxUploadMB))
		return
	}
	file, err := fileHeader.Open()
	if err != nil {
		fail(c, http.StatusBadRequest, "读取图片失败")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		fail(c, http.StatusBadRequest, "读取图片失败")
		return
	}
	if int64(len(data)) > maxBytes {
		bad(c, fmt.Sprintf("图片不能超过 %dMB", a.Cfg.MaxUploadMB))
		return
	}
	mimeType := http.DetectContentType(data)
	ext, ok := allowedImageTypes[mimeType]
	if !ok {
		bad(c, "只支持 JPG、PNG、GIF、WebP 图片")
		return
	}

	user := currentUser(c)
	if ok, retry := a.Limiter.Allow(userRateKey("upload", user.ID), 30, 10*time.Minute); !ok {
		tooMany(c, retry)
		return
	}
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])

	var existing models.Image
	if err := a.DB.Preload("User", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}).Where("user_id = ? AND hash = ?", user.ID, hash).First(&existing).Error; err == nil {
		if existing.User.ID == 0 {
			existing.User = *user
		}
		c.JSON(http.StatusOK, gin.H{"image": a.imagePayload(existing), "url": a.imageURLFor(existing)})
		return
	}

	// 三类上传在对象存储里各归其目录：images/、attachments/、media/。
	// 历史上图片没有前缀，直接落在桶根；新增前缀只影响新文件，旧 key 仍在库里，
	// 读取端按完整 Path 拼 URL，不依赖目录结构。
	relPath := filepath.ToSlash(filepath.Join("images", time.Now().Format("2006/01"), hash[:24]+ext))
	object, err := a.Storage.Put(c.Request.Context(), relPath, data, mimeType)
	if err != nil {
		log.Printf("保存图片失败: %v", err)
		fail(c, http.StatusInternalServerError, "保存图片失败")
		return
	}

	img := models.Image{
		UserID:   user.ID,
		Filename: safeImageName(fileHeader.Filename, ext),
		Provider: object.Provider,
		Path:     object.Key,
		URL:      object.URL,
		MIME:     mimeType,
		Size:     int64(len(data)),
		Hash:     hash,
	}
	if err := a.DB.Create(&img).Error; err != nil {
		if cleanupErr := a.Storage.For(object.Provider).Delete(context.Background(), object.Key); cleanupErr != nil {
			log.Printf("回滚图片对象失败: %v", cleanupErr)
		}
		fail(c, http.StatusInternalServerError, "保存图片记录失败")
		return
	}
	img.User = *user
	a.logAction(c, "上传图片", "image", img.ID, img.Filename)
	c.JSON(http.StatusCreated, gin.H{"image": a.imagePayload(img), "url": a.imageURLFor(img)})
}

// ImageList 分页返回当前用户的图片。
func (a *API) ImageList(c *gin.Context) {
	viewer := currentUser(c)
	page, size := pageParams(c)
	q := a.DB.Model(&models.Image{})
	if !isSuperAdmin(viewer) {
		q = q.Where("user_id = ?", viewer.ID)
	}
	if keyword := trim(c.Query("q")); keyword != "" {
		q = q.Where(`filename LIKE ? ESCAPE '!'`, likePattern(keyword))
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}
	var images []models.Image
	if err := q.Preload("User", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}).Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&images).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}
	items := make([]gin.H, 0, len(images))
	for _, img := range images {
		items = append(items, a.imagePayload(img))
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page, "pageSize": size})
}

// removeImageIfUnused 在图片不再被引用时删除存储对象。
func (a *API) removeImageIfUnused(ctx context.Context, provider, path string) {
	// 对象键只由“月份+内容哈希”决定，local 与 qiniu 可能同 path，
	// 计数必须带上 provider，否则另一个存储上的记录会挡住清理导致对象泄漏。
	var count int64
	if err := a.DB.Model(&models.Image{}).Where("provider = ? AND path = ?", provider, path).Count(&count).Error; err != nil {
		log.Printf("检查图片副本失败: %v", err)
		return
	}
	if count > 0 {
		return
	}
	if err := a.Storage.For(provider).Delete(ctx, path); err != nil {
		log.Printf("删除图片对象失败 (%s %s): %v", provider, path, err)
	}
}

// ImageDelete 删除图片及其存储文件。
func (a *API) ImageDelete(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var img models.Image
	if err := a.DB.First(&img, id).Error; err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			fail(c, 500, "读取图片失败")
			return
		}
		fail(c, http.StatusNotFound, "图片不存在")
		return
	}
	u := currentUser(c)
	if img.UserID != u.ID && !isSuperAdmin(u) {
		fail(c, http.StatusForbidden, "没有删除权限")
		return
	}
	// 存储迁移可能改变域名，按对象路径同时检查正文、改稿、附件与旧版本。
	key := img.Path
	if key == "" {
		key = img.URL
	}
	if key != "" {
		pattern := likePattern(key)
		for _, query := range []*gorm.DB{
			a.DB.Model(&models.Document{}).Where("content LIKE ? ESCAPE '!' OR draft_content LIKE ? ESCAPE '!' OR attachments LIKE ? ESCAPE '!'", pattern, pattern, pattern),
			a.DB.Model(&models.DocumentRevision{}).Where("content LIKE ? ESCAPE '!'", pattern),
			a.DB.Model(&models.Project{}).Where("cover_url LIKE ? ESCAPE '!' OR url LIKE ? ESCAPE '!'", pattern, pattern),
		} {
			var count int64
			if err := query.Count(&count).Error; err != nil {
				fail(c, 500, "检查图片引用失败")
				return
			}
			if count > 0 {
				fail(c, http.StatusConflict, "图片仍被内容或历史版本引用，已保留原图")
				return
			}
		}
	}
	provider, path := img.Provider, img.Path
	if err := a.DB.Delete(&img).Error; err != nil {
		fail(c, http.StatusInternalServerError, "删除失败")
		return
	}
	// 记录已删除，清理不能跟着请求生命周期走：客户端断开不该留下永远没人引用的对象。
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 30*time.Second)
	defer cancel()
	a.removeImageIfUnused(cleanupCtx, provider, path)
	a.logAction(c, "删除图片", "image", img.ID, img.Filename)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
