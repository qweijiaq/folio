package handlers

import (
	"net/http"
	"sort"
	"strings"

	"folio/server/models"

	"github.com/gin-gonic/gin"
)

// resourceItem 是资源型内容（faq/reading/report）的统一列表项：
// 只暴露公开卡片需要的字段，不带正文全文（列表用 abstract 即可）。
type resourceItem struct {
	ID          uint     `json:"id"`
	Title       string   `json:"title"`
	Abstract    string   `json:"abstract"`
	Content     string   `json:"content,omitempty"`
	Tags        []string `json:"tags"`
	PublishedAt any      `json:"publishedAt"`
	Sort        int      `json:"sort"`
}

// listResourceDocs 是 faq/reading/report 共用的列表查询：只取已发布的指定 kind，
// 支持按标签前缀（如 reading 的 type:book）筛选，按 sort DESC, id DESC 排序。
func (a *API) listResourceDocs(c *gin.Context, kind string, withContent bool) {
	page, size := pageParams(c)
	q := a.DB.Model(&models.Document{}).
		Where("kind = ? AND status = ?", kind, models.StatusPublished)
	if tag := trim(c.Query("tag")); tag != "" {
		q = q.Where(`tags LIKE ? ESCAPE '!'`, tagPattern(tag))
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}
	var docs []models.Document
	selects := "id, title, abstract, tags, sort, published_at, created_at"
	if withContent {
		selects += ", content"
	}
	if err := q.Select(selects).
		Order("sort DESC, COALESCE(published_at, created_at) DESC, id DESC").
		Offset((page - 1) * size).Limit(size).Find(&docs).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}
	items := make([]resourceItem, 0, len(docs))
	for _, d := range docs {
		published := any(nil)
		if d.PublishedAt != nil {
			published = d.PublishedAt
		} else if !d.CreatedAt.IsZero() {
			published = d.CreatedAt
		}
		item := resourceItem{
			ID:          d.ID,
			Title:       d.Title,
			Abstract:    d.Abstract,
			Tags:        d.Tags,
			PublishedAt: published,
			Sort:        d.Sort,
		}
		if withContent {
			item.Content = d.Content
		}
		items = append(items, item)
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page, "pageSize": size})
}

// FaqList 返回全部已发布 FAQ（kind=faq），答案默认随列表带回供折叠面板展开。
func (a *API) FaqList(c *gin.Context) {
	a.listResourceDocs(c, models.KindFAQ, true)
}

// readingTypeOf 从 tags 解析 reading 的分类（type:book|movie|music|podcast），无则空。
func readingTypeOf(tags []string) string {
	for _, t := range tags {
		if strings.HasPrefix(t, "type:") {
			return strings.TrimPrefix(t, "type:")
		}
	}
	return ""
}

// ReadingList 返回已发布书单/影音清单（kind=reading），支持 category 过滤。
// category 从 tags 的 type:xxx 解析，在内存里过滤（清单条目量级很小）。
func (a *API) ReadingList(c *gin.Context) {
	category := strings.ToLower(trim(c.Query("category")))
	if category == "" {
		a.listResourceDocs(c, models.KindReading, false)
		return
	}
	// 有分类过滤时先取全部（上限保护），再按 type 过滤并手动分页。
	page, size := pageParams(c)
	var docs []models.Document
	if err := a.DB.Model(&models.Document{}).
		Where("kind = ? AND status = ?", models.KindReading, models.StatusPublished).
		Order("sort DESC, COALESCE(published_at, created_at) DESC, id DESC").
		Limit(500).Find(&docs).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}
	matched := make([]models.Document, 0, len(docs))
	for _, d := range docs {
		if readingTypeOf(d.Tags) == category {
			matched = append(matched, d)
		}
	}
	sort.SliceStable(matched, func(i, j int) bool { return matched[i].Sort > matched[j].Sort })
	total := len(matched)
	start := (page - 1) * size
	if start > total {
		start = total
	}
	end := start + size
	if end > total {
		end = total
	}
	items := make([]resourceItem, 0, end-start)
	for _, d := range matched[start:end] {
		published := any(nil)
		if d.PublishedAt != nil {
			published = d.PublishedAt
		} else if !d.CreatedAt.IsZero() {
			published = d.CreatedAt
		}
		items = append(items, resourceItem{
			ID: d.ID, Title: d.Title, Abstract: d.Abstract, Tags: d.Tags, PublishedAt: published, Sort: d.Sort,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page, "pageSize": size})
}

// ReportList 返回已发布报告（kind=report），按 period 标签倒序（period:YYYY-MM）。
func (a *API) ReportList(c *gin.Context) {
	page, size := pageParams(c)
	var docs []models.Document
	if err := a.DB.Model(&models.Document{}).
		Select("id, title, abstract, tags, sort, published_at, created_at").
		Where("kind = ? AND status = ?", models.KindReport, models.StatusPublished).
		Find(&docs).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}
	sort.SliceStable(docs, func(i, j int) bool {
		pi, pj := periodOf(docs[i].Tags), periodOf(docs[j].Tags)
		if pi != pj {
			return pi > pj
		}
		return docs[i].ID > docs[j].ID
	})
	total := len(docs)
	start := (page - 1) * size
	if start > total {
		start = total
	}
	end := start + size
	if end > total {
		end = total
	}
	items := make([]resourceItem, 0, end-start)
	for _, d := range docs[start:end] {
		published := any(nil)
		if d.PublishedAt != nil {
			published = d.PublishedAt
		} else if !d.CreatedAt.IsZero() {
			published = d.CreatedAt
		}
		items = append(items, resourceItem{
			ID: d.ID, Title: d.Title, Abstract: d.Abstract, Tags: d.Tags, PublishedAt: published, Sort: d.Sort,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page, "pageSize": size})
}

// periodOf 从 tags 解析 period:YYYY-MM，无则空串（排序时排最后）。
func periodOf(tags []string) string {
	for _, t := range tags {
		if strings.HasPrefix(t, "period:") {
			return strings.TrimPrefix(t, "period:")
		}
	}
	return ""
}
