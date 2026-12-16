package handlers

import (
	"context"

	"fmt"
	foliostorage "folio/server/storage"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"folio/server/models"

	"github.com/gin-gonic/gin"
)

// 本地 → 对象存储的一次性迁移。
//
// 为什么需要它：切换 provider 只影响新上传，历史图片仍在本地磁盘。
// 迁移把本地文件按原 key 搬到七牛，再改库里的 provider/path/url；
// 正文里内嵌的 `/uploads/<key>` 也要改写成七牛地址，否则切完后文章图片会 404。
//
// 安全约束：
//   - 只有当前已是 qiniu、且本地确实有这个文件时才搬，搬一个改一条，失败逐条记录；
//   - 已迁移的记录（provider=qiniu）跳过，可重复执行；
//   - 正文改写只动 `/uploads/<真实存在的 key>`，不碰外链与其它路径；
//   - 迁移是后台任务，接口立即返回 jobID，前端轮询进度。

type migrationJob struct {
	mu        sync.Mutex
	Running   bool       `json:"running"`
	Total     int        `json:"total"`
	Done      int        `json:"done"`
	Failed    int        `json:"failed"`
	Migrated  int        `json:"migrated"`
	StartedAt time.Time  `json:"startedAt"`
	EndedAt   *time.Time `json:"endedAt"`
	LastError string     `json:"lastError"`
}

// migrateRequest 允许按范围迁移：all / images / media / attachments。
type migrateRequest struct {
	Scope string `json:"scope"`
}

// migrateJob 返回当前迁移任务状态。
func (a *API) migrateJob() *migrationJob {
	a.migrateMu.Lock()
	defer a.migrateMu.Unlock()
	if a.migrateState == nil {
		a.migrateState = &migrationJob{}
	}
	return a.migrateState
}

// AdminStorageMigrate 启动本地→七牛迁移。已在进行时返回 409。
func (a *API) AdminStorageMigrate(c *gin.Context) {
	if a.Storage.Provider() != "qiniu" {
		bad(c, "当前存储不是七牛：请先保存七牛配置并测试连接")
		return
	}
	var in migrateRequest
	if err := c.ShouldBindJSON(&in); err != nil && err.Error() != "EOF" {
		bad(c, "请求格式错误")
		return
	}
	scope := strings.ToLower(strings.TrimSpace(in.Scope))
	if scope == "" {
		scope = "all"
	}
	switch scope {
	case "all", "images", "media", "attachments":
	default:
		bad(c, "未知的迁移范围")
		return
	}

	job := a.migrateJob()
	job.mu.Lock()
	if job.Running {
		job.mu.Unlock()
		c.JSON(http.StatusConflict, gin.H{"error": "迁移正在进行中", "job": jobSnapshot(job)})
		return
	}
	job.Running = true
	job.Total, job.Done, job.Failed, job.Migrated = 0, 0, 0, 0
	job.LastError = ""
	job.StartedAt = time.Now()
	job.EndedAt = nil
	job.mu.Unlock()

	// 后台跑：接口立刻返回，前端轮询 /admin/storage/migrate/status。
	go a.runStorageMigration(scope)

	c.JSON(http.StatusAccepted, gin.H{"started": true, "job": jobSnapshot(job)})
}

// AdminStorageMigrateStatus 返回当前/最近一次迁移进度。
func (a *API) AdminStorageMigrateStatus(c *gin.Context) {
	job := a.migrateJob()
	job.mu.Lock()
	defer job.mu.Unlock()
	c.JSON(http.StatusOK, gin.H{"job": jobSnapshot(job)})
}

// jobSnapshot 生成迁移任务的对外快照。
func jobSnapshot(job *migrationJob) gin.H {
	return gin.H{
		"running":   job.Running,
		"total":     job.Total,
		"done":      job.Done,
		"failed":    job.Failed,
		"migrated":  job.Migrated,
		"startedAt": job.StartedAt,
		"endedAt":   job.EndedAt,
		"lastError": job.LastError,
	}
}

// runStorageMigration 串行处理三类资源，逐条上传并改库。失败不中断，
// 记录 lastError 并继续，最后再统一改写正文引用。
func (a *API) runStorageMigration(scope string) {
	job := a.migrateJob()
	defer func() {
		job.mu.Lock()
		job.Running = false
		now := time.Now()
		job.EndedAt = &now
		job.mu.Unlock()
	}()

	// 先把三类待迁移项收集齐，便于给出 total 与进度。
	var images []models.Image
	var assets []models.MediaAsset
	if scope == "all" || scope == "images" {
		a.DB.Where("provider <> ?", "qiniu").Find(&images)
	}
	if scope == "all" || scope == "media" {
		a.DB.Where("provider <> ? OR provider IS NULL", "qiniu").Find(&assets)
	}
	job.mu.Lock()
	job.Total = len(images) + len(assets)
	job.mu.Unlock()

	ctx := context.Background()
	for i := range images {
		a.migrateImage(ctx, job, &images[i])
	}
	for i := range assets {
		a.migrateAsset(ctx, job, &assets[i])
	}

	// 附件是文档 JSON 里的 URL，单独一轮改写。
	if scope == "all" || scope == "attachments" {
		a.migrateAttachmentsInDocs(ctx, job)
	}

	// 正文 / 摘要里的 /uploads/<key> 统一改写（只改确实迁移到七牛的那些 key）。
	a.rewriteUploadsInContent(ctx, job)
}

// migrateStorage 返回迁移目标存储：生产走七牛；测试可注入桩。
func (a *API) migrateStorage() foliostorage.Storage {
	if a.migrateTarget != nil {
		return a.migrateTarget
	}
	return a.Storage.For("qiniu")
}

// localPathFor 把存储 key 解析成上传目录里的绝对路径，并挡住越界。
func (a *API) localPathFor(key string) (string, bool) {
	key = strings.TrimLeft(filepath.ToSlash(strings.TrimSpace(key)), "/")
	if key == "" {
		return "", false
	}
	rel := filepath.ToSlash(filepath.Clean(filepath.FromSlash(key)))
	if rel == "." || strings.HasPrefix(rel, "../") || rel == ".." {
		return "", false
	}
	root, err := filepath.Abs(a.Cfg.UploadDir)
	if err != nil {
		return "", false
	}
	full := filepath.Join(root, filepath.FromSlash(rel))
	if !strings.HasPrefix(full, root+string(filepath.Separator)) {
		return "", false
	}
	return full, true
}

// migrateImage 把一条本地图片搬到七牛并改库；文件不存在视为失败但不算致命。
func (a *API) migrateImage(ctx context.Context, job *migrationJob, img *models.Image) {
	defer a.jobTick(job)
	full, ok := a.localPathFor(img.Path)
	if !ok {
		a.jobFail(job, fmt.Sprintf("图片 #%d 路径非法: %q", img.ID, img.Path))
		return
	}
	data, err := os.ReadFile(full)
	if err != nil {
		a.jobFail(job, fmt.Sprintf("图片 #%d 本地文件缺失: %v", img.ID, err))
		return
	}
	object, err := a.migrateStorage().Put(ctx, img.Path, data, img.MIME)
	if err != nil {
		a.jobFail(job, fmt.Sprintf("图片 #%d 上传七牛失败: %v", img.ID, err))
		return
	}
	if err := a.DB.Model(&models.Image{}).Where("id = ?", img.ID).Updates(map[string]any{
		"provider": object.Provider,
		"path":     object.Key,
		"url":      object.URL,
	}).Error; err != nil {
		a.jobFail(job, fmt.Sprintf("图片 #%d 改库失败: %v", img.ID, err))
		return
	}
	a.rememberMigratedKey(img.Path, object.URL)
	a.jobOK(job)
}

// migrateAsset 迁移一条媒体资产（含缩略图不可迁移，只处理主文件）。
func (a *API) migrateAsset(ctx context.Context, job *migrationJob, asset *models.MediaAsset) {
	defer a.jobTick(job)
	if strings.TrimSpace(asset.Path) == "" {
		a.jobFail(job, fmt.Sprintf("媒体 #%d 没有存储路径", asset.ID))
		return
	}
	full, ok := a.localPathFor(asset.Path)
	if !ok {
		a.jobFail(job, fmt.Sprintf("媒体 #%d 路径非法: %q", asset.ID, asset.Path))
		return
	}
	data, err := os.ReadFile(full)
	if err != nil {
		a.jobFail(job, fmt.Sprintf("媒体 #%d 本地文件缺失: %v", asset.ID, err))
		return
	}
	object, err := a.migrateStorage().Put(ctx, asset.Path, data, asset.MIMEType)
	if err != nil {
		a.jobFail(job, fmt.Sprintf("媒体 #%d 上传七牛失败: %v", asset.ID, err))
		return
	}
	if err := a.DB.Model(&models.MediaAsset{}).Where("id = ?", asset.ID).Updates(map[string]any{
		"provider": object.Provider,
		"path":     object.Key,
		"file_url": object.URL,
	}).Error; err != nil {
		a.jobFail(job, fmt.Sprintf("媒体 #%d 改库失败: %v", asset.ID, err))
		return
	}
	a.rememberMigratedKey(asset.Path, object.URL)
	a.jobOK(job)
}

// migrateAttachmentsInDocs 把文档附件里的本地 URL 换成七牛地址。
// 附件只存 URL 不存 key，按 `/uploads/<key>` 反解并上传。
func (a *API) migrateAttachmentsInDocs(ctx context.Context, job *migrationJob) {
	var docs []models.Document
	if err := a.DB.Select("id", "attachments").Find(&docs).Error; err != nil {
		a.jobFail(job, "读取附件失败: "+err.Error())
		return
	}
	for _, doc := range docs {
		if len(doc.Attachments) == 0 {
			continue
		}
		changed := false
		next := make([]models.Attachment, len(doc.Attachments))
		copy(next, doc.Attachments)
		for i, att := range next {
			if !strings.HasPrefix(att.URL, "/uploads/") {
				continue
			}
			key := strings.TrimPrefix(att.URL, "/uploads/")
			url, ok := a.copyLocalToQiniu(ctx, job, key, att.MIME)
			if !ok {
				continue
			}
			next[i].URL = url
			changed = true
		}
		if !changed {
			continue
		}
		if err := a.DB.Model(&models.Document{}).Where("id = ?", doc.ID).Update("attachments", next).Error; err != nil {
			a.jobFail(job, fmt.Sprintf("文档 #%d 附件改库失败: %v", doc.ID, err))
		}
	}
}

// copyLocalToQiniu 上传一个已知 key 的本地文件，返回七牛 URL。
func (a *API) copyLocalToQiniu(ctx context.Context, job *migrationJob, key, mime string) (string, bool) {
	full, ok := a.localPathFor(key)
	if !ok {
		a.jobFail(job, "非法路径: "+key)
		return "", false
	}
	data, err := os.ReadFile(full)
	if err != nil {
		a.jobFail(job, "本地文件缺失: "+key)
		return "", false
	}
	if mime == "" {
		mime = http.DetectContentType(data)
	}
	object, err := a.migrateStorage().Put(ctx, key, data, mime)
	if err != nil {
		a.jobFail(job, "上传七牛失败 "+key+": "+err.Error())
		return "", false
	}
	a.rememberMigratedKey(key, object.URL)
	return object.URL, true
}

// rewriteUploadsInContent 把正文/摘要里 `/uploads/<key>` 改写为七牛 URL。
// 只替换本次确实迁移成功的 key，避免把没迁移的文件改坏。
func (a *API) rewriteUploadsInContent(ctx context.Context, job *migrationJob) {
	a.migrateMu.Lock()
	keys := make(map[string]string, len(a.migratedKeys))
	for k, v := range a.migratedKeys {
		keys[k] = v
	}
	a.migrateMu.Unlock()
	if len(keys) == 0 {
		return
	}
	var docs []models.Document
	if err := a.DB.Select("id", "content", "abstract").Find(&docs).Error; err != nil {
		a.jobFail(job, "读取正文失败: "+err.Error())
		return
	}
	for _, doc := range docs {
		content := doc.Content
		abstract := doc.Abstract
		changed := false
		for key, url := range keys {
			from := "/uploads/" + key
			if strings.Contains(content, from) {
				content = strings.ReplaceAll(content, from, url)
				changed = true
			}
			if strings.Contains(abstract, from) {
				abstract = strings.ReplaceAll(abstract, from, url)
				changed = true
			}
		}
		if !changed {
			continue
		}
		if err := a.DB.Model(&models.Document{}).Where("id = ?", doc.ID).
			Updates(map[string]any{"content": content, "abstract": abstract}).Error; err != nil {
			a.jobFail(job, fmt.Sprintf("文档 #%d 正文改写失败: %v", doc.ID, err))
		}
	}
}

// RedirectUploads 兜底旧地址：本地没有该文件、但页面上仍引用了 /uploads/<key> 时，
// 若该 key 已迁移到七牛，302 过去，避免切存储后历史文章图片 404。
func (a *API) RedirectUploads(c *gin.Context) {
	key := strings.TrimPrefix(c.Param("filepath"), "/")
	if key == "" || a.Storage.Provider() != "qiniu" {
		c.String(http.StatusNotFound, "not found")
		return
	}
	// 只有当本地确实没有、且能确认是原上传对象时才跳转，防止把任意路径反射到外站。
	a.migrateMu.Lock()
	url, ok := a.migratedKeys[key]
	a.migrateMu.Unlock()
	if !ok {
		c.String(http.StatusNotFound, "not found")
		return
	}
	c.Redirect(http.StatusFound, url)
}

// jobTick 更新迁移任务心跳时间。
func (a *API) jobTick(job *migrationJob) {
	job.mu.Lock()
	job.Done++
	job.mu.Unlock()
}

// jobOK 将迁移任务标记为完成。
func (a *API) jobOK(job *migrationJob) {
	job.mu.Lock()
	job.Migrated++
	job.mu.Unlock()
}

// jobFail 将迁移任务标记为失败并记录原因。
func (a *API) jobFail(job *migrationJob, msg string) {
	job.mu.Lock()
	job.Failed++
	job.LastError = msg
	job.mu.Unlock()
}

// rememberMigratedKey 记录 旧 key → 新 URL，供正文改写与旧链接重定向使用。
func (a *API) rememberMigratedKey(key, url string) {
	key = strings.TrimLeft(filepath.ToSlash(strings.TrimSpace(key)), "/")
	if key == "" || url == "" {
		return
	}
	a.migrateMu.Lock()
	if a.migratedKeys == nil {
		a.migratedKeys = map[string]string{}
	}
	a.migratedKeys[key] = url
	a.migrateMu.Unlock()
}

// SetMigrateTarget 仅用于测试注入迁移目标存储。
func (a *API) SetMigrateTarget(target foliostorage.Storage) {
	a.migrateTarget = target
}
