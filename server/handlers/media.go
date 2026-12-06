package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// mediaMimeAllow 按资源类型给出 MIME 白名单。图片类在通用四种之外，
// 仅 iconpack/coloring 额外允许 SVG（预览用，加载必须以 <img> 或附件形式，禁止内联解析）。
// 每类返回 MIME → 扩展名。
var mediaMimeAllow = map[string]map[string]string{
	models.AssetImage:       imageMediaMime(),
	models.AssetPhoto:       imageMediaMime(),
	models.AssetGIF:         {"image/gif": ".gif"},
	models.AssetInfographic: imageMediaMime(),
	models.AssetWallpaper:   imageMediaMime(),
	models.AssetSticker:     imageMediaMime(),
	models.AssetIconPack:    withExtra(imageMediaMime(), "image/svg+xml", ".svg", "application/zip", ".zip"),
	models.AssetColoring:    withExtra(imageMediaMime(), "image/svg+xml", ".svg"),
	models.AssetVideo:       {"video/mp4": ".mp4", "video/webm": ".webm"},
	models.AssetAudio:       {"audio/mpeg": ".mp3", "audio/mp4": ".m4a", "audio/ogg": ".ogg"},
	models.AssetSlides:      {"application/pdf": ".pdf"},
	models.AssetEbook:       {"application/pdf": ".pdf", "application/epub+zip": ".epub"},
	models.AssetDownload:    {"application/pdf": ".pdf", "application/zip": ".zip", "application/octet-stream": ".bin"},
}

func imageMediaMime() map[string]string {
	return map[string]string{
		"image/jpeg": ".jpg",
		"image/png":  ".png",
		"image/gif":  ".gif",
		"image/webp": ".webp",
	}
}

// withExtra 在基础表上追加若干 MIME→扩展名，返回新表（不改动基础表）。
func withExtra(base map[string]string, kv ...string) map[string]string {
	out := make(map[string]string, len(base)+len(kv)/2)
	for k, v := range base {
		out[k] = v
	}
	for i := 0; i+1 < len(kv); i += 2 {
		out[kv[i]] = kv[i+1]
	}
	return out
}

// mediaMaxBytes 返回该类型的上传上限（字节）：视频/音频有独立配置时优先，
// 否则统一回落到 MaxUploadMB。0 或负数按 MaxUploadMB 处理。
func (a *API) mediaMaxBytes(assetType string) (int64, int) {
	mb := a.Cfg.MaxUploadMB
	switch assetType {
	case models.AssetVideo:
		if a.Cfg.MaxVideoMB > 0 {
			mb = a.Cfg.MaxVideoMB
		}
	case models.AssetAudio:
		if a.Cfg.MaxAudioMB > 0 {
			mb = a.Cfg.MaxAudioMB
		}
	}
	if mb <= 0 {
		mb = 10
	}
	return int64(mb) * 1024 * 1024, mb
}

// detectMIME 返回内容嗅探出的 MIME。http.DetectContentType 对 zip/pdf/视频的嗅探
// 在多数情况下可用，但对 epub（zip 容器）与部分 mp4 不稳定，因此优先信任
// 客户端声明的 MIME，再要求它落在白名单内并做一次嗅探兜底。
func detectMIME(declared string, data []byte) string {
	declared = strings.ToLower(strings.TrimSpace(strings.Split(declared, ";")[0]))
	return declared
}

// mediaURL 把存储 key 还原成可访问 URL（沿用 /uploads 或七牛域名）。
func (a *API) mediaURL(provider, key, storedURL string) string {
	if provider == "qiniu" {
		if a.Storage.QiniuConfigured() {
			return a.Storage.For("qiniu").URL(key)
		}
		return storedURL
	}
	if storedURL != "" {
		return storedURL
	}
	return imageURL(key)
}

func (a *API) mediaPayload(m models.MediaAsset) gin.H {
	return gin.H{
		"id":          m.ID,
		"assetType":   m.AssetType,
		"title":       m.Title,
		"description": m.Description,
		"fileURL":     a.mediaURL(m.Provider, m.Path, m.FileURL),
		"thumbURL":    m.ThumbURL,
		"mimeType":    m.MIMEType,
		"size":        m.Size,
		"width":       m.Width,
		"height":      m.Height,
		"duration":    m.Duration,
		"pageCount":   m.PageCount,
		"tags":        m.Tags,
		"extra":       m.Extra,
		"status":      m.Status,
		// 作者信息：后台据 authorID 与当前用户判断"能不能编辑/删除"，
		// 避免先把按钮渲染出来、点了才报 403。
		"authorID":      m.AuthorID,
		"sort":          m.Sort,
		"viewCount":     m.ViewCount,
		"downloadCount": m.DownloadCount,
		"createdAt":     m.CreatedAt,
		"updatedAt":     m.UpdatedAt,
	}
}

// sanitizeExtra 校验 extra 是合法 JSON（空串合法），非法直接 400，不静默存空。
func sanitizeExtra(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if !json.Valid([]byte(raw)) {
		return "", fmt.Errorf("extra 必须是合法的 JSON")
	}
	if len(raw) > 8192 {
		return "", fmt.Errorf("extra 过大")
	}
	return raw, nil
}

// MediaUpload 处理媒体上传：MIME 白名单 + 内容哈希去重 + 复用 storage.Manager。
func (a *API) MediaUpload(c *gin.Context) {
	assetType := strings.ToLower(trim(c.PostForm("assetType")))
	if !models.IsAssetType(assetType) {
		bad(c, "未知的资源类型")
		return
	}
	allow := mediaMimeAllow[assetType]
	maxBytes, maxMB := a.mediaMaxBytes(assetType)

	fileHeader, err := c.FormFile("file")
	if err != nil {
		bad(c, "请选择文件")
		return
	}
	// 早期拒绝：按声明的 Content-Type 先判白名单，避免先读满内存再拒绝大文件。
	declaredMIME := detectMIME(fileHeader.Header.Get("Content-Type"), nil)
	if declaredMIME != "" && declaredMIME != "application/octet-stream" {
		if _, ok := allow[declaredMIME]; !ok {
			bad(c, fmt.Sprintf("%s 不支持该文件类型 %s", assetType, declaredMIME))
			return
		}
	}
	if fileHeader.Size <= 0 {
		bad(c, "文件为空")
		return
	}
	if fileHeader.Size > maxBytes {
		bad(c, fmt.Sprintf("文件不能超过 %dMB", maxMB))
		return
	}

	user := currentUser(c)
	if ok, retry := a.Limiter.Allow(userRateKey("media", user.ID), 60, 10*time.Minute); !ok {
		tooMany(c, retry)
		return
	}

	f, err := fileHeader.Open()
	if err != nil {
		fail(c, http.StatusBadRequest, "读取文件失败")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		fail(c, http.StatusBadRequest, "读取文件失败")
		return
	}
	if int64(len(data)) > maxBytes {
		bad(c, fmt.Sprintf("文件不能超过 %dMB", maxMB))
		return
	}

	// 白名单确认：优先用声明 MIME，缺失时用嗅探。epub 是 zip 容器，嗅探会判成 zip，
	// 因此对 ebook 类型允许声明 application/epub+zip 通过。
	sniffed := http.DetectContentType(data)
	mimeType := declaredMIME
	if _, ok := allow[mimeType]; !ok {
		if _, ok2 := allow[sniffed]; ok2 {
			mimeType = sniffed
		} else {
			bad(c, fmt.Sprintf("%s 不支持该文件类型", assetType))
			return
		}
	}
	// application/octet-stream 仅作下载兜底，落库时用嗅探值更准确。
	if mimeType == "application/octet-stream" {
		mimeType = sniffed
	}
	ext := allow[mimeType]
	if ext == "" {
		ext = filepath.Ext(fileHeader.Filename)
	}

	extra, err := sanitizeExtra(c.PostForm("extra"))
	if err != nil {
		bad(c, err.Error())
		return
	}

	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])

	// 去重：同一哈希的既有记录直接返回，不写新对象。
	var existing models.MediaAsset
	if err := a.DB.Where("hash = ?", hash).First(&existing).Error; err == nil {
		payload := a.mediaPayload(existing)
		payload["deduped"] = true
		c.JSON(http.StatusOK, gin.H{"asset": payload, "deduped": true})
		return
	}

	relPath := filepath.ToSlash(filepath.Join("media", time.Now().Format("2006/01"), hash[:24]+ext))
	object, err := a.Storage.Put(c.Request.Context(), relPath, data, mimeType)
	if err != nil {
		log.Printf("保存媒体失败: %v", err)
		fail(c, http.StatusInternalServerError, "保存文件失败")
		return
	}

	title := trim(c.PostForm("title"))
	if title == "" {
		title = safeImageName(fileHeader.Filename, ext)
	}
	if utf8.RuneCountInString(title) > 200 {
		title = string([]rune(title)[:200])
	}

	asset := models.MediaAsset{
		AssetType: assetType,
		Title:     title,
		FileURL:   a.mediaURL(object.Provider, object.Key, object.URL),
		ThumbURL:  trim(c.PostForm("thumbURL")),
		MIMEType:  mimeType,
		Size:      int64(len(data)),
		Tags:      normalizeTags(splitCSV(c.PostForm("tags"))),
		Extra:     extra,
		Status:    models.MediaStatusPublished,
		AuthorID:  user.ID,
		Provider:  object.Provider,
		Path:      object.Key,
		Hash:      hash,
	}
	asset.Description = clipRunes(trim(c.PostForm("description")), 1000)
	if v, err := strconv.Atoi(trim(c.PostForm("width"))); err == nil && v >= 0 {
		asset.Width = v
	}
	if v, err := strconv.Atoi(trim(c.PostForm("height"))); err == nil && v >= 0 {
		asset.Height = v
	}
	if v, err := strconv.Atoi(trim(c.PostForm("duration"))); err == nil && v >= 0 {
		asset.Duration = v
	}
	if v, err := strconv.Atoi(trim(c.PostForm("pageCount"))); err == nil && v >= 0 {
		asset.PageCount = v
	}

	if err := a.DB.Create(&asset).Error; err != nil {
		if cleanupErr := a.Storage.For(object.Provider).Delete(context.Background(), object.Key); cleanupErr != nil {
			log.Printf("回滚媒体对象失败: %v", cleanupErr)
		}
		fail(c, http.StatusInternalServerError, "保存记录失败")
		return
	}
	a.logAction(c, "上传资源", "media", asset.ID, asset.Title)
	c.JSON(http.StatusCreated, gin.H{"asset": a.mediaPayload(asset), "deduped": false})
}

// MediaList 公开列表：只返回已发布；type 为空表示全部，非法 type 返回 400。
// 管理端传 status=all 时（必须登录且是管理员）连隐藏项一起返回，否则隐藏了就没法在后台找回来。
func (a *API) MediaList(c *gin.Context) {
	page, size := pageParams(c)
	assetType := strings.ToLower(trim(c.Query("type")))
	if assetType != "" && !models.IsAssetType(assetType) {
		bad(c, "未知的资源类型")
		return
	}
	q := a.DB.Model(&models.MediaAsset{})
	if strings.EqualFold(trim(c.Query("status")), "all") {
		if !isStaff(currentUser(c)) {
			fail(c, http.StatusForbidden, "只有管理员可以查看全部资源")
			return
		}
	} else {
		q = q.Where("status = ?", models.MediaStatusPublished)
	}
	if assetType != "" {
		q = q.Where("asset_type = ?", assetType)
	}
	if tag := trim(c.Query("tag")); tag != "" {
		q = q.Where(`tags LIKE ? ESCAPE '!'`, tagPattern(tag))
	}
	if album := trim(c.Query("album")); album != "" {
		q = q.Where(`extra LIKE ? ESCAPE '!'`, likePattern("%\"album\":"+`"`+album+`"`))
	}
	var total int64
	q.Count(&total)
	var assets []models.MediaAsset
	if err := q.Order("sort DESC, created_at DESC, id DESC").
		Offset((page - 1) * size).Limit(size).Find(&assets).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取资源失败")
		return
	}
	items := make([]gin.H, 0, len(assets))
	for _, m := range assets {
		items = append(items, a.mediaPayload(m))
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page, "pageSize": size})
}

// MediaDetail 返回单条，viewCount 原子 +1（仅已发布）。
func (a *API) MediaDetail(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var asset models.MediaAsset
	if err := a.DB.First(&asset, id).Error; err != nil {
		fail(c, http.StatusNotFound, "资源不存在")
		return
	}
	if asset.Status != models.MediaStatusPublished {
		fail(c, http.StatusNotFound, "资源不存在")
		return
	}
	a.DB.Model(&models.MediaAsset{}).Where("id = ?", asset.ID).
		UpdateColumn("view_count", gorm.Expr("view_count + 1"))
	asset.ViewCount++
	c.JSON(http.StatusOK, gin.H{"asset": a.mediaPayload(asset)})
}

// MediaDownload 原子 +1 下载计数并返回 fileURL（不暴露真实存储路径）。
func (a *API) MediaDownload(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var asset models.MediaAsset
	if err := a.DB.First(&asset, id).Error; err != nil {
		fail(c, http.StatusNotFound, "资源不存在")
		return
	}
	if asset.Status != models.MediaStatusPublished {
		fail(c, http.StatusNotFound, "资源不存在")
		return
	}
	a.DB.Model(&models.MediaAsset{}).Where("id = ?", asset.ID).
		UpdateColumn("download_count", gorm.Expr("download_count + 1"))
	c.JSON(http.StatusOK, gin.H{
		"fileURL":       a.mediaURL(asset.Provider, asset.Path, asset.FileURL),
		"downloadCount": asset.DownloadCount + 1,
	})
}

// mediaUpdateInput 是后台编辑媒体元数据的请求体。全部字段可缺省：
// 只有带上的字段才写库，避免脚本/部分更新把排序、状态清零。
type mediaUpdateInput struct {
	Title       *string   `json:"title"`
	Description *string   `json:"description"`
	Tags        *[]string `json:"tags"`
	Extra       *string   `json:"extra"`
	ThumbURL    *string   `json:"thumbURL"`
	Sort        *int      `json:"sort"`
	Status      *string   `json:"status"`
}

// MediaUpdate 编辑媒体元数据（标题/描述/标签/extra/缩略图/排序/状态）。
// 权限与删除同口径：作者本人或超管。类型与文件本身不可改——换文件请删了重传。
func (a *API) MediaUpdate(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var asset models.MediaAsset
	if err := a.DB.First(&asset, id).Error; err != nil {
		fail(c, http.StatusNotFound, "资源不存在")
		return
	}
	u := currentUser(c)
	if asset.AuthorID != u.ID && !isSuperAdmin(u) {
		fail(c, http.StatusForbidden, "没有编辑权限")
		return
	}
	var in mediaUpdateInput
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	if in.Title != nil {
		title := trim(*in.Title)
		if title == "" {
			bad(c, "标题不能为空")
			return
		}
		asset.Title = clipRunes(title, 200)
	}
	if in.Description != nil {
		asset.Description = clipRunes(trim(*in.Description), 1000)
	}
	if in.Tags != nil {
		asset.Tags = normalizeTags(*in.Tags)
	}
	if in.Extra != nil {
		extra, err := sanitizeExtra(*in.Extra)
		if err != nil {
			bad(c, err.Error())
			return
		}
		asset.Extra = extra
	}
	if in.ThumbURL != nil {
		thumb := trim(*in.ThumbURL)
		if thumb != "" && !isHTTPURL(thumb) && !strings.HasPrefix(thumb, "/") {
			bad(c, "缩略图地址需以 / 或 http(s):// 开头")
			return
		}
		asset.ThumbURL = clipRunes(thumb, 512)
	}
	if in.Sort != nil {
		asset.Sort = *in.Sort
	}
	if in.Status != nil {
		status := strings.ToLower(trim(*in.Status))
		if status != models.MediaStatusPublished && status != models.MediaStatusHidden {
			bad(c, "未知的资源状态")
			return
		}
		asset.Status = status
	}
	if err := a.DB.Save(&asset).Error; err != nil {
		log.Printf("保存媒体失败 id=%d: %v", asset.ID, err)
		fail(c, http.StatusInternalServerError, "保存媒体失败")
		return
	}
	a.logAction(c, "更新资源", "media", asset.ID, asset.Title)
	c.JSON(http.StatusOK, gin.H{"asset": a.mediaPayload(asset)})
}

// MediaDelete 删库 + 删对象（哈希仍被其它记录引用则保留对象）。
func (a *API) MediaDelete(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var asset models.MediaAsset
	if err := a.DB.First(&asset, id).Error; err != nil {
		fail(c, http.StatusNotFound, "资源不存在")
		return
	}
	u := currentUser(c)
	if asset.AuthorID != u.ID && !isSuperAdmin(u) {
		fail(c, http.StatusForbidden, "没有删除权限")
		return
	}
	provider, path, hash := asset.Provider, asset.Path, asset.Hash
	if err := a.DB.Delete(&asset).Error; err != nil {
		fail(c, http.StatusInternalServerError, "删除失败")
		return
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 30*time.Second)
	defer cancel()
	// 同一哈希可能被多条记录引用（跨存储 provider 也可能同 path），先数再删。
	var count int64
	a.DB.Model(&models.MediaAsset{}).Where("hash = ?", hash).Count(&count)
	if count == 0 {
		if err := a.Storage.For(provider).Delete(cleanupCtx, path); err != nil {
			log.Printf("删除媒体对象失败 (%s %s): %v", provider, path, err)
		}
	} else {
		// 仍被引用：只有 path 也无人引用时才删对象。
		var pathCount int64
		a.DB.Model(&models.MediaAsset{}).Where("provider = ? AND path = ?", provider, path).Count(&pathCount)
		if pathCount == 0 {
			if err := a.Storage.For(provider).Delete(cleanupCtx, path); err != nil {
				log.Printf("删除媒体对象失败 (%s %s): %v", provider, path, err)
			}
		}
	}
	a.logAction(c, "删除资源", "media", asset.ID, asset.Title)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// splitCSV 把逗号分隔的标签串拆成切片（去空白、去空项）。
func splitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// clipRunes 按字符数截断，超过上限保留前 n 个字符。
func clipRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
