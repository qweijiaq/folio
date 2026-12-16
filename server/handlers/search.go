package handlers

import (
	"math"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// searchCandidateLimit 是参与打分的候选文档上限；超过它时 total 要按实际候选数收敛，
// 否则前端会翻到永远为空的页码。配合候选查询里的"标题命中优先"排序，
// 标题含关键词的老文档不会被最新发布内容的洪水挤出候选窗口。
const searchCandidateLimit = 2000

// searchKeywordMax 是关键词长度上限（按 rune 计）。搜索是公开接口，超长关键词
// 会把 LIKE 模式拼得很长，既浪费 DB 扫描也在打日志时放大体积。
const searchKeywordMax = 64

// searchRateLimit / searchRateWindow：每 IP 10 次/分钟。
// 搜索比列表多一次全表 LIKE 扫描，匿名可刷，必须限流；沿用登录等接口的同一套
// 固定窗口限流器（见 ratelimit.go），单进程内即可。
const (
	searchRateLimit  = 10
	searchRateWindow = time.Minute
)

type searchScoredDoc struct {
	doc   models.Document
	score float64
}

// searchPlainText 将 Markdown 转为用于检索和摘要的纯文本。
func searchPlainText(md string) string {
	s := reFence.ReplaceAllString(md, " ")
	s = reImage.ReplaceAllString(s, " ")
	s = reLink.ReplaceAllString(s, "$1")
	s = reHTML.ReplaceAllString(s, " ")
	s = reMarks.ReplaceAllString(s, " ")
	return strings.TrimSpace(reSpaces.ReplaceAllString(s, " "))
}

// searchSnippet 围绕命中词生成搜索结果摘要。
func searchSnippet(content string, terms []string, limit int) string {
	text := searchPlainText(content)
	if text == "" {
		return ""
	}
	lower := strings.ToLower(text)
	index := -1
	for _, candidate := range terms {
		if pos := strings.Index(lower, candidate); pos >= 0 && (index < 0 || pos < index) {
			index = pos
		}
	}
	if index < 0 {
		return truncateRunes(text, limit)
	}
	runeIndex := utf8.RuneCountInString(text[:index])
	runes := []rune(text)
	start := runeIndex - 36
	if start < 0 {
		start = 0
	}
	end := start + limit
	if end > len(runes) {
		end = len(runes)
	}
	snippet := strings.TrimSpace(string(runes[start:end]))
	if start > 0 {
		snippet = "…" + snippet
	}
	if end < len(runes) {
		snippet += "…"
	}
	return snippet
}

// searchTermScore 按命中次数计算字段得分。
func searchTermScore(text string, terms []string, weight float64) float64 {
	if text == "" {
		return 0
	}
	lower := strings.ToLower(text)
	score := 0.0
	for _, term := range terms {
		if term == "" {
			continue
		}
		// ASCII 词做边界判断，避免 go 命中 good 这类情况；词性只判断一次。
		ascii := true
		for _, r := range term {
			if r < 'a' || r > 'z' {
				ascii = false
				break
			}
		}
		count := 0
		for offset := 0; offset < len(lower); {
			idx := strings.Index(lower[offset:], term)
			if idx < 0 {
				break
			}
			start := offset + idx
			end := start + len(term)
			beforeOK := start == 0 || lower[start-1] < 'a' || lower[start-1] > 'z'
			afterOK := end == len(lower) || lower[end] < 'a' || lower[end] > 'z'
			if !ascii || (beforeOK && afterOK) {
				count++
			}
			offset = start + len(term)
		}
		if count > 0 {
			score += weight * (1 + math.Log(float64(count)))
		}
	}
	return score
}

// searchTagsFrom 汇总文档标签并按热度排序。
func searchTagsFrom(docs []models.Document, limit int) []tagCount {
	counts := map[string]int{}
	for _, doc := range docs {
		for _, tag := range doc.Tags {
			counts[tag]++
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
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items
}

// Search 对文章和文档做加权检索，返回相关度排序、摘要片段和标签建议。
func (a *API) Search(c *gin.Context) {
	// 限流只算"真的在检索"的请求：空关键词的空态请求不打 DB，不该消耗配额。
	keyword := trim(c.Query("q"))
	tag := trim(c.Query("tag"))
	if utf8.RuneCountInString(keyword) > searchKeywordMax {
		bad(c, "搜索词最多 64 个字符")
		return
	}
	if keyword != "" || tag != "" {
		if ok, retry := a.Limiter.Allow(ipRateKey("search", c.ClientIP()), searchRateLimit, searchRateWindow); !ok {
			tooMany(c, retry)
			return
		}
	}
	kind := strings.ToLower(trim(c.Query("kind")))
	// 未指定时收敛到 ContentKinds；不允许只有列表页的 show 类 kind 混进来。
	if !models.IsContentKind(kind) {
		kind = ""
	}
	page, size := pageParams(c)
	if size > 30 {
		size = 30
	}
	if keyword == "" && tag == "" {
		c.JSON(http.StatusOK, gin.H{
			"items":    []models.Document{},
			"total":    0,
			"counts":   emptySearchCounts(),
			"page":     page,
			"pageSize": size,
			"tags":     []tagCount{},
		})
		return
	}
	terms := qaTerms(keyword)
	if len(terms) == 0 && keyword != "" {
		terms = []string{strings.ToLower(keyword)}
	}
	if len(terms) > 12 {
		terms = terms[:12]
	}
	viewer := currentUser(c)
	hidden := a.hiddenDocIDs(viewer)

	build := func(withKind string) *gorm.DB {
		query := a.DB.Model(&models.Document{}).Where("status = ?", models.StatusPublished).
			Where("search_hidden = ?", false)
		if len(hidden) > 0 {
			query = query.Where("id NOT IN ?", hidden)
		}
		if tag != "" {
			query = query.Where(`tags LIKE ? ESCAPE '!'`, tagPattern(tag))
		}
		if len(terms) > 0 {
			// 外层必须再包一层括号（与 logs.go 立规一致）：多个 AND 之间若夹着裸 OR，
			// 按 SQL 优先级后面的 OR 分支会绕过 status/search_hidden/kind 过滤。
			cond, args := likeMatchWhere(terms, "title", "abstract", "content", "tags")
			query = query.Where(cond, args...)
		}
		if withKind != "" {
			query = query.Where("kind = ?", withKind)
		} else {
			query = query.Where("kind IN ?", models.ContentKinds())
		}
		return query
	}

	// 按 kind 取计数：前端据此渲染「全部 / 文章 / 文档 / 问答 …」页签。
	// 一次 GROUP BY 查完全部分类，替代按 kind 逐个 COUNT；count 失败不能伪装成“没有搜索结果”。
	kinds := models.ContentKinds()
	kindCounts := make(map[string]int64, len(kinds))
	for _, k := range kinds {
		kindCounts[k] = 0
	}
	var countRows []struct {
		Kind  string
		Count int64
	}
	if err := build("").Select("kind, COUNT(*) AS count").Group("kind").Scan(&countRows).Error; err != nil {
		fail(c, http.StatusInternalServerError, "搜索失败")
		return
	}
	allCount := int64(0)
	for _, row := range countRows {
		kindCounts[row.Kind] = row.Count
		allCount += row.Count
	}

	var candidates []models.Document
	candQuery := build(kind).Preload("Category").Preload("Author", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	})
	// SQL 层的相关性近似：标题命中首个检索词的文档排在最前，其余仍按时间倒序。
	// 纯时间排序会让"最新发布"把命中的老文档挤出 Limit 窗口，Go 端打分再准也看不到它们。
	// CASE 里的值走占位符；CASE/LIKE ESCAPE/COALESCE 在 SQLite 与 MySQL 方言均可用。
	if len(terms) > 0 {
		candQuery = candQuery.Order(clause.OrderBy{Expression: &clause.Expr{
			SQL:  "CASE WHEN title LIKE ? ESCAPE '!' THEN 0 ELSE 1 END, COALESCE(published_at, created_at) DESC, id DESC",
			Vars: []any{likePattern(terms[0])},
		}})
	} else {
		candQuery = candQuery.Order("COALESCE(published_at, created_at) DESC, id DESC")
	}
	if err := candQuery.Limit(searchCandidateLimit).Find(&candidates).Error; err != nil {
		fail(c, http.StatusInternalServerError, "搜索失败")
		return
	}

	suggestions := searchTagsFrom(candidates, 10)
	phrase := qaNormalize(keyword)
	scored := make([]searchScoredDoc, 0, len(candidates))
	for _, doc := range candidates {
		score := 0.0
		if keyword != "" {
			tagsText := strings.Join(doc.Tags, " ")
			score += searchTermScore(doc.Title, terms, 10)
			score += searchTermScore(tagsText, terms, 7)
			score += searchTermScore(doc.Abstract, terms, 4)
			score += searchTermScore(doc.Content, terms, 1)
			if phrase != "" {
				if strings.Contains(qaNormalize(doc.Title), phrase) {
					score += 32
				}
				if strings.Contains(qaNormalize(tagsText), phrase) {
					score += 16
				}
				if strings.Contains(qaNormalize(doc.Abstract), phrase) {
					score += 8
				}
			}
		}
		scored = append(scored, searchScoredDoc{doc: doc, score: score})
	}
	if keyword != "" {
		sort.SliceStable(scored, func(i, j int) bool {
			if scored[i].score == scored[j].score {
				return scored[i].doc.ID > scored[j].doc.ID
			}
			return scored[i].score > scored[j].score
		})
	}
	total := allCount
	if kind != "" {
		total = kindCounts[kind]
	}
	// 候选集被 Limit 截断时，全量 total 会让前端翻到后面的页码永远是空的。
	if len(candidates) >= searchCandidateLimit && total > int64(len(scored)) {
		total = int64(len(scored))
	}
	start := (page - 1) * size
	if start > len(scored) {
		start = len(scored)
	}
	end := start + size
	if end > len(scored) {
		end = len(scored)
	}
	items := make([]models.Document, 0, end-start)
	for _, item := range scored[start:end] {
		doc := item.doc
		if keyword != "" {
			// 摘要只服务当前页，排序分页后再生成，避免为未返回的候选做全量纯文本转换。
			if snippet := searchSnippet(doc.Content+"\n\n"+doc.Abstract, terms, 150); snippet != "" {
				doc.Abstract = snippet
			}
		}
		doc.Content = ""
		items = append(items, doc)
	}
	counts := gin.H{"all": allCount}
	for k, n := range kindCounts {
		counts[k] = n
	}
	c.JSON(http.StatusOK, gin.H{
		"items":    items,
		"total":    total,
		"counts":   counts,
		"page":     page,
		"pageSize": size,
		"tags":     suggestions,
	})
}

// emptySearchCounts 是「还没输入关键词」时的空态计数，键与真实计数保持一致，
// 前端不必为两种形状写两套取值逻辑。
func emptySearchCounts() gin.H {
	counts := gin.H{"all": 0}
	for _, k := range models.ContentKinds() {
		counts[k] = 0
	}
	return counts
}
