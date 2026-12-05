package handlers

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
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

// resourceQuery 是 faq/reading/report 列表共用的过滤条件：
// 已发布的指定 kind + 可选标签 / 分类（type:xxx）过滤。
// 过滤与分页全部下推 SQL，total 与 items 走同一条件，翻页不会截断或重复。
func (a *API) resourceQuery(c *gin.Context, kind string) *gorm.DB {
	q := a.DB.Model(&models.Document{}).
		Where("kind = ? AND status = ?", kind, models.StatusPublished)
	if tag := trim(c.Query("tag")); tag != "" {
		q = q.Where(`tags LIKE ? ESCAPE '!'`, tagPattern(tag))
	}
	if category := readingCategory(c); category != "" && kind == models.KindReading {
		q = q.Where(`tags LIKE ? ESCAPE '!'`, tagPattern("type:"+category))
	}
	return q
}

// listResourceDocs 是 faq/reading/report 共用的列表查询：只取已发布的指定 kind，
// 支持按标签前缀（如 reading 的 type:book）筛选，按 sort DESC, 发布时间 DESC, id DESC 排序。
// withTagFacet 打开时额外返回全量标签 facet（分页后前端仍能展示完整的分类计数）。
func (a *API) listResourceDocs(c *gin.Context, kind string, withContent, withTagFacet bool) {
	page, size := pageParams(c)
	q := a.resourceQuery(c, kind)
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
		item := resourceItem{
			ID:          d.ID,
			Title:       d.Title,
			Abstract:    d.Abstract,
			Tags:        d.Tags,
			PublishedAt: publishedOf(d),
			Sort:        d.Sort,
		}
		if withContent {
			item.Content = d.Content
		}
		items = append(items, item)
	}
	payload := gin.H{"items": items, "total": total, "page": page, "pageSize": size}
	if withTagFacet {
		facet, err := a.resourceTagFacet(kind)
		if err != nil {
			fail(c, http.StatusInternalServerError, "读取失败")
			return
		}
		payload["tags"] = facet
	}
	c.JSON(http.StatusOK, payload)
}

// resourceTagFacet 统计某个资源 kind 已发布条目的标签分布（按出现次数倒序）。
// 前端拿它渲染筛选条：计数覆盖全集，不受当前页大小影响。
func (a *API) resourceTagFacet(kind string) ([]tagCount, error) {
	var raw []string
	if err := a.DB.Model(&models.Document{}).
		Where("kind = ? AND status = ?", kind, models.StatusPublished).
		Pluck("tags", &raw).Error; err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, s := range raw {
		var tags []string
		if err := json.Unmarshal([]byte(s), &tags); err != nil {
			continue
		}
		for _, t := range tags {
			if t = trim(t); t != "" {
				counts[t]++
			}
		}
	}
	items := make([]tagCount, 0, len(counts))
	for name, count := range counts {
		items = append(items, tagCount{Name: name, Count: count})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Count == items[j].Count {
			return items[i].Name < items[j].Name
		}
		return items[i].Count > items[j].Count
	})
	return items, nil
}

// publishedOf 取发布时间，缺失时退回创建时间，都没有则为 null。
func publishedOf(d models.Document) any {
	if d.PublishedAt != nil {
		return d.PublishedAt
	}
	if !d.CreatedAt.IsZero() {
		return d.CreatedAt
	}
	return nil
}

// readingCategory 从 query 读取清单分类，只认白名单四档，避免任意标签被当成筛选条件。
func readingCategory(c *gin.Context) string {
	category := strings.ToLower(trim(c.Query("category")))
	switch category {
	case "book", "movie", "music", "podcast":
		return category
	}
	return ""
}

// FaqList 返回全部已发布 FAQ（kind=faq），答案默认随列表带回供折叠面板展开。
func (a *API) FaqList(c *gin.Context) {
	a.listResourceDocs(c, models.KindFAQ, true, true)
}

// ReadingList 返回已发布书单/影音清单（kind=reading），支持 category（type:xxx）过滤。
// 分类过滤与分页都下推 SQL：此前先取 500 条再内存过滤，超量会静默丢数据。
func (a *API) ReadingList(c *gin.Context) {
	a.listResourceDocs(c, models.KindReading, false, false)
}

// ReportList 返回已发布报告（kind=report）。排序、计数与分页全部在 SQL 里完成：
// 此前是全表读进内存再 sort.SliceStable，报告一多就是 O(N) 内存 + 全表扫。
// 更新序（updated_at DESC）表示「最近整理的排前面」，period 标签调整后列表会跟着动。
func (a *API) ReportList(c *gin.Context) {
	page, size := pageParams(c)
	q := a.resourceQuery(c, models.KindReport)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}
	var docs []models.Document
	if err := q.Select("id, title, abstract, tags, sort, published_at, created_at").
		Order("updated_at DESC, id DESC").
		Offset((page - 1) * size).Limit(size).Find(&docs).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}
	items := make([]resourceItem, 0, len(docs))
	for _, d := range docs {
		items = append(items, resourceItem{
			ID:          d.ID,
			Title:       d.Title,
			Abstract:    d.Abstract,
			Tags:        d.Tags,
			PublishedAt: publishedOf(d),
			Sort:        d.Sort,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page, "pageSize": size})
}
