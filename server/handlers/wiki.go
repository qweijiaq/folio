package handlers

import (
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type docLinkItem struct {
	ID          uint       `json:"id"`
	Kind        string     `json:"kind"`
	Title       string     `json:"title"`
	Abstract    string     `json:"abstract,omitempty"`
	PublishedAt *time.Time `json:"publishedAt,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
}

// DocLinks 返回可见的已发布内容标题，供前端把 [[标题]] 解析成站内链接。
func (a *API) DocLinks(c *gin.Context) {
	viewer := currentUser(c)
	q := a.DB.Model(&models.Document{}).Where("kind IN ?", models.ContentKinds()).Where("status = ?", models.StatusPublished)
	if hidden := a.hiddenDocIDs(viewer); len(hidden) > 0 {
		q = q.Where("id NOT IN ?", hidden)
	}
	var docs []models.Document
	// 取一条余量用来判断是否被截断：超过上限时前端需要知道 [[标题]] 解析可能不全。
	const docLinkLimit = 5000
	if err := q.Select("id", "kind", "title").Order("title ASC, id ASC").Limit(docLinkLimit + 1).Find(&docs).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取链接索引失败")
		return
	}
	truncated := false
	if len(docs) > docLinkLimit {
		docs = docs[:docLinkLimit]
		truncated = true
	}
	items := make([]docLinkItem, 0, len(docs))
	for _, doc := range docs {
		items = append(items, docLinkItem{ID: doc.ID, Kind: doc.Kind, Title: doc.Title})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "truncated": truncated})
}

// wikiLinkPattern 匹配正文里的 [[标题]]。
var wikiLinkPattern = regexp.MustCompile(`\[\[([^\[\]\n]{1,200})\]\]`)

// extractWikiLinks 提取正文里引用的标题（去重、保序、限 200 条）。
func extractWikiLinks(content string) []string {
	matches := wikiLinkPattern.FindAllStringSubmatch(content, 200)
	seen := make(map[string]bool, len(matches))
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		title := strings.TrimSpace(m[1])
		if title == "" || seen[title] {
			continue
		}
		seen[title] = true
		out = append(out, title)
	}
	return out
}

// rebuildDocReferences 在内容写入后刷新该文档的引用索引。
// 失败只记日志：反链查询还有正文 LIKE 兜底，不该让正文保存因此失败。
func (a *API) rebuildDocReferences(doc *models.Document) {
	titles := extractWikiLinks(doc.Content)
	err := a.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("source_id = ?", doc.ID).Delete(&models.DocReference{}).Error; err != nil {
			return err
		}
		if len(titles) == 0 {
			return nil
		}
		rows := make([]models.DocReference, 0, len(titles))
		for _, title := range titles {
			rows = append(rows, models.DocReference{SourceID: doc.ID, Title: title})
		}
		return tx.Create(&rows).Error
	})
	if err != nil {
		log.Printf("更新内容引用索引失败 doc=%d: %v", doc.ID, err)
	}
}

// DocBacklinks 返回引用指定文档的反向链接列表。
func (a *API) DocBacklinks(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var doc models.Document
	if err := a.DB.First(&doc, id).Error; err != nil {
		fail(c, http.StatusNotFound, "内容不存在")
		return
	}
	viewer := currentUser(c)
	if doc.Kind != models.KindDoc || (doc.Status != models.StatusPublished && !canEdit(viewer, &doc)) {
		fail(c, http.StatusNotFound, "内容不存在")
		return
	}
	if !a.canViewDocument(viewer, &doc) {
		fail(c, http.StatusNotFound, "内容不存在")
		return
	}
	title := strings.TrimSpace(doc.Title)
	if title == "" {
		c.JSON(http.StatusOK, gin.H{"items": []docLinkItem{}})
		return
	}
	q := a.DB.Model(&models.Document{}).Where("kind IN ?", models.ContentKinds()).
		Where("status = ? AND id <> ?", models.StatusPublished, doc.ID)
	// 优先走引用索引；老内容还没建索引时退回正文 LIKE，保证反链不丢。
	var sourceIDs []uint
	if err := a.DB.Model(&models.DocReference{}).
		Where("lower(title) = lower(?)", title).
		Order("source_id DESC").Limit(200).Pluck("source_id", &sourceIDs).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取反向链接失败")
		return
	}
	if len(sourceIDs) > 0 {
		q = q.Where("id IN ?", sourceIDs)
	} else {
		q = q.Where("content LIKE ? ESCAPE '!'", likePattern("[["+title+"]]"))
	}
	if hidden := a.hiddenDocIDs(viewer); len(hidden) > 0 {
		q = q.Where("id NOT IN ?", hidden)
	}
	var docs []models.Document
	if err := q.Select("id", "kind", "title", "abstract", "published_at", "created_at").
		Order("COALESCE(published_at, created_at) DESC, id DESC").Limit(50).Find(&docs).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取反向链接失败")
		return
	}
	items := make([]docLinkItem, 0, len(docs))
	for _, item := range docs {
		items = append(items, docLinkItem{
			ID: item.ID, Kind: item.Kind, Title: item.Title, Abstract: item.Abstract,
			PublishedAt: item.PublishedAt, CreatedAt: item.CreatedAt,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}
