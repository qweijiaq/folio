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
	q := a.DB.Model(&models.Document{}).Where("status = ?", models.StatusPublished)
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

// Graph 把可见已发布内容的双向链接画成节点-边，供前端知识图谱使用。
// 边来源与 DocBacklinks 同口径：DocReference.title 与目标文档标题（大小写不敏感）匹配。
// 上限 200 节点 / 400 边，超出置 truncated。私密/隐藏内容与其它公开读接口一致地过滤掉。
func (a *API) Graph(c *gin.Context) {
	viewer := currentUser(c)
	q := a.DB.Model(&models.Document{}).Where("status = ?", models.StatusPublished)
	if hidden := a.hiddenDocIDs(viewer); len(hidden) > 0 {
		q = q.Where("id NOT IN ?", hidden)
	}
	const nodeLimit = 200
	const edgeLimit = 400
	var docs []models.Document
	// 取一条余量判断是否截断。
	if err := q.Select("id", "kind", "title").Order("COALESCE(published_at, created_at) DESC, id DESC").Limit(nodeLimit + 1).Find(&docs).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取图谱失败")
		return
	}
	truncated := false
	if len(docs) > nodeLimit {
		docs = docs[:nodeLimit]
		truncated = true
	}
	// 标题 → 节点 ID（全部小写比较）。同标题多篇时取先出现的（最新一篇）。
	byTitle := make(map[string]uint, len(docs))
	nodes := make([]graphNode, 0, len(docs))
	ids := make(map[uint]bool, len(docs))
	for _, d := range docs {
		title := strings.ToLower(strings.TrimSpace(d.Title))
		if title != "" {
			if _, exists := byTitle[title]; !exists {
				byTitle[title] = d.ID
			}
		}
		ids[d.ID] = true
		nodes = append(nodes, graphNode{ID: d.ID, Title: d.Title, Kind: d.Kind})
	}
	if len(docs) == 0 {
		c.JSON(http.StatusOK, gin.H{"nodes": []graphNode{}, "edges": []graphEdge{}, "truncated": false})
		return
	}
	// 引用按源文档聚合，再映射到目标节点；仅保留两端都在可见集合里的边。
	sourceIDs := make([]uint, 0, len(docs))
	for _, d := range docs {
		sourceIDs = append(sourceIDs, d.ID)
	}
	var refs []models.DocReference
	if err := a.DB.Where("source_id IN ?", sourceIDs).Limit(edgeLimit * 4).Find(&refs).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取图谱失败")
		return
	}
	// 引用索引可能为空（老内容或直接写库导入的数据没走 rebuildDocReferences）。
	// 此时退回正文 LIKE 兜底，与 DocBacklinks 同口径，保证图谱不因缺索引而空掉。
	if len(refs) == 0 {
		refs = a.graphReferencesByContent(sourceIDs, byTitle)
	}
	type pair struct{ source, target uint }
	seenPair := map[pair]bool{}
	reverse := map[pair]bool{}
	edges := make([]graphEdge, 0, edgeLimit)
	for _, ref := range refs {
		target, ok := byTitle[strings.ToLower(strings.TrimSpace(ref.Title))]
		if !ok || !ids[ref.SourceID] || target == ref.SourceID {
			continue
		}
		key := pair{ref.SourceID, target}
		if seenPair[key] {
			continue
		}
		seenPair[key] = true
		reverse[pair{target, ref.SourceID}] = true
		if len(edges) >= edgeLimit {
			truncated = true
			break
		}
		edges = append(edges, graphEdge{Source: ref.SourceID, Target: target})
	}
	for i := range edges {
		if reverse[pair{edges[i].Source, edges[i].Target}] {
			edges[i].Bidirectional = true
		}
	}
	c.JSON(http.StatusOK, gin.H{"nodes": nodes, "edges": edges, "truncated": truncated})
}

type graphNode struct {
	ID    uint   `json:"id"`
	Title string `json:"title"`
	Kind  string `json:"kind"`
}

type graphEdge struct {
	Source        uint `json:"source"`
	Target        uint `json:"target"`
	Bidirectional bool `json:"bidirectional"`
}

// graphReferencesByContent 是引用索引缺失时的兜底：扫描源文档正文里出现的
// [[标题]]，只要标题命中可见节点就记一条引用。上限 200 节点时成本可控。
func (a *API) graphReferencesByContent(sourceIDs []uint, byTitle map[string]uint) []models.DocReference {
	if len(sourceIDs) == 0 || len(byTitle) == 0 {
		return nil
	}
	var docs []models.Document
	if err := a.DB.Where("id IN ?", sourceIDs).Select("id", "content").Find(&docs).Error; err != nil {
		return nil
	}
	refs := make([]models.DocReference, 0)
	for _, d := range docs {
		for _, title := range extractWikiLinks(d.Content) {
			if _, ok := byTitle[strings.ToLower(strings.TrimSpace(title))]; ok {
				refs = append(refs, models.DocReference{SourceID: d.ID, Title: title})
			}
		}
	}
	return refs
}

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
	if doc.Status != models.StatusPublished && !canEdit(viewer, &doc) {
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
	q := a.DB.Model(&models.Document{}).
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
