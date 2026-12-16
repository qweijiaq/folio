package handlers

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 归档 schema 版本：以后调整目录/字段口径时递增，恢复脚本可据此分支。
const exportSchemaVersion = 1

// yamlQuote 为 YAML 字符串添加必要的引号与转义。
func yamlQuote(value string) string {
	value = strings.ReplaceAll(value, "\\", "\\\\")
	value = strings.ReplaceAll(value, `"`, `\"`)
	value = strings.ReplaceAll(value, "\n", " ")
	return `"` + value + `"`
}

// exportFilename 生成安全的导出文件名。
func exportFilename(title string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		return "untitled"
	}
	replacer := strings.NewReplacer("/", "-", "\\", "-", ":", "-", "*", "-", "?", "-", "\"", "-", "<", "-", ">", "-", "|", "-", "\n", " ")
	title = replacer.Replace(title)
	runes := []rune(title)
	if len(runes) > 60 {
		title = string(runes[0:60])
	}
	return strings.Trim(title, " .")
}

// exportSection 把 kind 映射到归档目录。资源型内容（reading/report）各有自己的目录，
// 未知 kind 退回「kind+s」，宁可多一个目录也不要把它混进 articles。
var exportSections = map[string]string{
	models.KindArticle: "articles",
	models.KindDoc:     "docs",
	models.KindReading: "reading",
	models.KindReport:  "reports",
}

// exportSection 将文档类型映射为导出目录名。
func exportSection(kind string) string {
	if section, ok := exportSections[kind]; ok {
		return section
	}
	if strings.TrimSpace(kind) == "" {
		return "other"
	}
	return sanitizeZipSegment(kind) + "s"
}

// sanitizeZipSegment 只保留可安全出现在 zip 路径里的字符，避免 kind 之类的外部值拼出 ../。
func sanitizeZipSegment(value string) string {
	var b strings.Builder
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "other"
	}
	return b.String()
}

// ExportContent 导出全站归档：所有内容型 kind + 策展 + 项目 + 媒体清单 + manifest。
//
// 两个必须守住的点：
//  1. 直接写 ResponseWriter 流式打包，不再整包驻留内存——内容多的站点一次导出就是几百 MB；
//  2. 每写一条检查请求上下文，客户端断开就中止，不要继续白白读库写 socket。
//
// 二进制媒体不在包里（见 README 与 media_manifest.json），这一点必须诚实说明。
func (a *API) ExportContent(c *gin.Context) {
	var docs []models.Document
	query := a.DB.Preload("Category").Preload("Author", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	})
	if hidden := a.hiddenDocIDs(currentUser(c)); len(hidden) > 0 {
		query = query.Where("id NOT IN ?", hidden)
	}
	// 导出以“成功即视为备份完成”为前提，查询失败不能静默产出空档案。
	if err := query.Order("kind ASC, id ASC").Find(&docs).Error; err != nil {
		fail(c, http.StatusInternalServerError, "导出失败")
		return
	}

	var collections []models.Collection
	if err := a.DB.Order("id ASC").Find(&collections).Error; err != nil {
		fail(c, http.StatusInternalServerError, "导出失败")
		return
	}

	var projects []models.Project
	if err := a.DB.Order(projectOrder).Find(&projects).Error; err != nil {
		fail(c, http.StatusInternalServerError, "导出失败")
		return
	}

	var assets []models.MediaAsset
	if err := a.DB.Order("id ASC").Find(&assets).Error; err != nil {
		fail(c, http.StatusInternalServerError, "导出失败")
		return
	}

	siteName := a.siteSetting().SiteName
	if strings.TrimSpace(siteName) == "" {
		siteName = a.Cfg.SiteName
	}

	exportedAt := time.Now()
	filename := fmt.Sprintf("folio-export-%s.zip", exportedAt.Format("20060102-1504"))
	c.Header("Content-Disposition", `attachment; filename="`+filename+`"`)
	c.Header("Content-Type", "application/zip")
	// 归档大小事先不可知，明确不缓存：中途断开时浏览器不会留下半截缓存副本。
	c.Header("Cache-Control", "no-store")

	writer := zip.NewWriter(c.Writer)
	ctx := c.Request.Context()

	// abort 用于「已经开始写响应」之后的失败：此时不能再改状态码，
	// 只能记日志并终止打包，让客户端收到截断的归档（比假装成功安全）。
	abort := func(err error) {
		log.Printf("导出全站归档中断: %v", err)
		_ = writer.Close()
	}
	cancelled := func() bool {
		select {
		case <-ctx.Done():
			return true
		default:
			return false
		}
	}

	// README：诚实说明包里有什么、没有什么。
	readme, err := writer.Create("README.md")
	if err != nil {
		abort(err)
		return
	}
	fmt.Fprintf(readme, "# %s 全站归档\n\n", siteName)
	fmt.Fprintf(readme, "生成时间：%s\n\n", exportedAt.Format(time.RFC3339))
	fmt.Fprintf(readme, "## 包含\n\n")
	fmt.Fprintf(readme, "- `articles/` `docs/` `reading/` `reports/`：各 kind 的正文 Markdown（含 frontmatter：标题、分类、标签、状态、作者、时间）\n")
	fmt.Fprintf(readme, "- `collections/*.json`：策展合集（含条目）、`projects.json`：项目墙、`manifest.json`：本次导出的条数与 schema 版本\n")
	fmt.Fprintf(readme, "- `media_manifest.json`：媒体资产清单（类型、标题、URL/存储 key、大小）\n\n")
	fmt.Fprintf(readme, "## 不包含（重要）\n\n")
	fmt.Fprintf(readme, "**媒体二进制没有打进这个包。** 图片、视频、音频等文件仍在站内 `uploads/` 或对象存储里，\n")
	fmt.Fprintf(readme, "请按 `media_manifest.json` 的清单，另行备份 `uploads/` 目录或对象存储桶。\n")
	fmt.Fprintf(readme, "只靠这个 zip 恢复站点会缺失全部媒体文件。\n\n")
	fmt.Fprintf(readme, "## 恢复建议\n\n")
	fmt.Fprintf(readme, "Markdown 保留原始正文与 frontmatter，可按目录重建内容；策展与项目用同名 JSON 回灌。\n")

	// 各 kind 的实际写入条数，最后写进 manifest（比另跑 GROUP BY 更贴近真实产出）。
	counts := map[string]int{}
	written := 0

	for _, doc := range docs {
		if cancelled() {
			abort(ctx.Err())
			return
		}
		section := exportSection(doc.Kind)
		name := fmt.Sprintf("%s/%d-%s.md", section, doc.ID, exportFilename(doc.Title))
		entry, err := writer.Create(name)
		if err != nil {
			abort(err)
			return
		}
		tags, _ := json.Marshal(doc.Tags)
		category := ""
		if doc.Category != nil {
			category = doc.Category.Name
		}
		parent := "null"
		if doc.ParentID != nil {
			parent = fmt.Sprintf("%d", *doc.ParentID)
		}
		fmt.Fprintf(entry, "---\n")
		fmt.Fprintf(entry, "title: %s\n", yamlQuote(doc.Title))
		fmt.Fprintf(entry, "kind: %s\n", doc.Kind)
		fmt.Fprintf(entry, "status: %s\n", doc.Status)
		fmt.Fprintf(entry, "author: %s\n", yamlQuote(doc.Author.Nickname))
		if category != "" {
			fmt.Fprintf(entry, "category: %s\n", yamlQuote(category))
		}
		fmt.Fprintf(entry, "tags: %s\n", tags)
		if strings.TrimSpace(doc.Abstract) != "" {
			fmt.Fprintf(entry, "abstract: %s\n", yamlQuote(doc.Abstract))
		}
		fmt.Fprintf(entry, "created: %s\n", doc.CreatedAt.Format(time.RFC3339))
		fmt.Fprintf(entry, "updated: %s\n", doc.UpdatedAt.Format(time.RFC3339))
		fmt.Fprintf(entry, "parentID: %s\n", parent)
		fmt.Fprintf(entry, "private: %t\n", doc.Private)
		fmt.Fprintf(entry, "---\n\n# %s\n\n%s\n", doc.Title, doc.Content)
		counts[doc.Kind]++
		written++
	}

	// 策展合集：一条一个 JSON，文件名带 id 与清洗后的标题，条目原样保留。
	for _, col := range collections {
		if cancelled() {
			abort(ctx.Err())
			return
		}
		entry, err := writer.Create(fmt.Sprintf("collections/%d-%s.json", col.ID, exportFilename(col.Title)))
		if err != nil {
			abort(err)
			return
		}
		payload := gin.H{
			"id":          col.ID,
			"title":       col.Title,
			"description": col.Description,
			"ownerID":     col.OwnerID,
			"official":    col.Official,
			"visibility":  col.Visibility,
			"status":      col.Status,
			"items":       col.Items,
			"createdAt":   col.CreatedAt,
			"updatedAt":   col.UpdatedAt,
		}
		_ = json.NewEncoder(entry).Encode(payload)
	}

	if cancelled() {
		abort(ctx.Err())
		return
	}
	if err := writeZipJSON(writer, "projects.json", projects); err != nil {
		abort(err)
		return
	}

	if cancelled() {
		abort(ctx.Err())
		return
	}
	// 媒体清单：给恢复者一份「该去对象存储捞哪些文件」的账，而不是假装文件已备份。
	mediaEntries := make([]gin.H, 0, len(assets))
	for _, asset := range assets {
		mediaEntries = append(mediaEntries, gin.H{
			"id":       asset.ID,
			"type":     asset.AssetType,
			"title":    asset.Title,
			"url":      a.mediaURL(asset.Provider, asset.Path, asset.FileURL),
			"key":      asset.Path,
			"provider": asset.Provider,
			"mimeType": asset.MIMEType,
			"size":     asset.Size,
		})
	}
	if err := writeZipJSON(writer, "media_manifest.json", gin.H{
		"note":  "媒体二进制未打进本包，请按此清单另行备份 uploads/ 或对象存储",
		"count": len(mediaEntries),
		"items": mediaEntries,
	}); err != nil {
		abort(err)
		return
	}

	if cancelled() {
		abort(ctx.Err())
		return
	}
	// manifest 最后写：counts 来自实际写入的条目，因此与包内文件严格一致。
	manifest := gin.H{
		"site":          siteName,
		"exportedAt":    exportedAt.Format(time.RFC3339),
		"schemaVersion": exportSchemaVersion,
		"counts":        counts,
		"totalContent":  written,
		"collections":   len(collections),
		"projects":      len(projects),
		"media":         len(mediaEntries),
	}
	if err := writeZipJSON(writer, "manifest.json", manifest); err != nil {
		abort(err)
		return
	}

	if err := writer.Close(); err != nil {
		// 响应体早已开始，只能记录：客户端会收到不完整归档并自行失败，这比假装成功好。
		log.Printf("导出全站归档收尾失败: %v", err)
	}
}

// writeZipJSON 在归档里写一个缩进 JSON 文件（便于人读 diff）。
func writeZipJSON(writer *zip.Writer, name string, payload any) error {
	entry, err := writer.Create(name)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	_, err = entry.Write(append(data, '\n'))
	return err
}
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
