package handlers

import (
	"net/http"
	"sort"
	"strings"

	"folio/server/models"

	"github.com/gin-gonic/gin"
)

// 全站搜索：文章类（documents）之外，把资源库、项目、合集、策展、外链作品也纳入。
// 与 /api/search 的区别：/api/search 是「内容检索」的评分+分页长列表，
// 这里返回按资源类型分组的「一眼看清命中哪些类型」的小结，供搜索页分组展示。
//
// 每个分组固定最多 N 条 + 该类型的总命中数，前端据此显示「查看全部」。

const (
	globalGroupLimit   = 6  // 每组返回条数
	globalKeywordLimit = 64 // 与 /api/search 同口径
)

// globalSearchResult 是一组统一形状的结果，避免前端为每种资源写一套卡片。
type globalSearchResult struct {
	ID       uint     `json:"id"`
	Kind     string   `json:"kind"` // document/media/project/series/collection/work
	Title    string   `json:"title"`
	Summary  string   `json:"summary"`
	URL      string   `json:"url"`      // 站内地址或外链
	External bool     `json:"external"` // 外链作品为 true，前端新标签打开
	Badge    string   `json:"badge"`    // 类型徽标（资源类型 / 频道名）
	Tags     []string `json:"tags,omitempty"`
}

// GlobalSearch 返回按类型分组的搜索结果。无关键词时返回空分组。
func (a *API) GlobalSearch(c *gin.Context) {
	keyword := trim(c.Query("q"))
	if runeLen(keyword) > globalKeywordLimit {
		bad(c, "搜索词最多 64 个字符")
		return
	}
	if keyword == "" {
		c.JSON(http.StatusOK, gin.H{"groups": []gin.H{}, "total": 0})
		return
	}
	// 与 /api/search 共用限流桶：聚合搜索比单表搜索更重，不能成为放大入口。
	if ok, retry := a.Limiter.Allow(ipRateKey("search", c.ClientIP()), searchRateLimit, searchRateWindow); !ok {
		tooMany(c, retry)
		return
	}

	like := likePattern(keyword)
	groups := make([]gin.H, 0, 6)
	total := 0

	addGroup := func(key, label string, items []globalSearchResult, count int) {
		if count == 0 {
			return
		}
		total += count
		groups = append(groups, gin.H{
			"key":   key,
			"label": label,
			"total": count,
			"items": items,
		})
	}

	// 1) 文章/文档/问答/书单/报告：复用现有语料口径，按相关度简单排序取前 N。
	var docs []models.Document
	docQuery := a.DB.Model(&models.Document{}).
		Where("status = ? AND search_hidden = ?", models.StatusPublished, false).
		Where("kind IN ?", models.ContentKinds()).
		Where("(title LIKE ? ESCAPE '!' OR abstract LIKE ? ESCAPE '!' OR tags LIKE ? ESCAPE '!')", like, like, like)
	if hidden := a.hiddenDocIDs(currentUser(c)); len(hidden) > 0 {
		docQuery = docQuery.Where("id NOT IN ?", hidden)
	}
	var docCount int64
	docQuery.Count(&docCount)
	if err := docQuery.Order("COALESCE(published_at, created_at) DESC, id DESC").Limit(globalGroupLimit).Find(&docs).Error; err != nil {
		fail(c, http.StatusInternalServerError, "搜索失败")
		return
	}
	docItems := make([]globalSearchResult, 0, len(docs))
	for _, d := range docs {
		docItems = append(docItems, globalSearchResult{
			ID:      d.ID,
			Kind:    "document",
			Title:   d.Title,
			Summary: clipRunesStr(d.Abstract, 120),
			URL:     contentPath(d.Kind, d.ID),
			Badge:   kindLabelCN(d.Kind),
			Tags:    d.Tags,
		})
	}
	addGroup("document", "文章与文档", docItems, int(docCount))

	// 2) 资源库媒体：标题/描述/标签命中，已发布。
	var assets []models.MediaAsset
	assetQuery := a.DB.Model(&models.MediaAsset{}).Where("status = ?", models.MediaStatusPublished).
		Where("(title LIKE ? ESCAPE '!' OR description LIKE ? ESCAPE '!' OR tags LIKE ? ESCAPE '!')", like, like, like)
	var assetCount int64
	assetQuery.Count(&assetCount)
	if err := assetQuery.Order("sort DESC, created_at DESC, id DESC").Limit(globalGroupLimit).Find(&assets).Error; err != nil {
		fail(c, http.StatusInternalServerError, "搜索失败")
		return
	}
	assetItems := make([]globalSearchResult, 0, len(assets))
	for _, m := range assets {
		assetItems = append(assetItems, globalSearchResult{
			ID:      m.ID,
			Kind:    "media",
			Title:   m.Title,
			Summary: clipRunesStr(m.Description, 120),
			URL:     "/media/" + m.AssetType,
			Badge:   mediaTypeLabels[m.AssetType],
			Tags:    m.Tags,
		})
	}
	addGroup("media", "资源库", assetItems, int(assetCount))

	// 3) 项目：标题/简介/结果/标签命中，已公开。
	var projects []models.Project
	projectQuery := a.DB.Model(&models.Project{}).Where("visible = ?", true).
		Where("(title LIKE ? ESCAPE '!' OR summary LIKE ? ESCAPE '!' OR outcome LIKE ? ESCAPE '!' OR tags LIKE ? ESCAPE '!')", like, like, like, like)
	var projectCount int64
	projectQuery.Count(&projectCount)
	if err := projectQuery.Order(projectOrder).Limit(globalGroupLimit).Find(&projects).Error; err != nil {
		fail(c, http.StatusInternalServerError, "搜索失败")
		return
	}
	projectItems := make([]globalSearchResult, 0, len(projects))
	for _, p := range projects {
		url := p.URL
		external := false
		if url == "" {
			// 没有外链的项目落到项目墙（卡片本身也在那页可看）。
			url = "/projects"
		} else {
			external = true
		}
		projectItems = append(projectItems, globalSearchResult{
			ID:       p.ID,
			Kind:     "project",
			Title:    p.Title,
			Summary:  clipRunesStr(p.Summary, 120),
			URL:      url,
			External: external,
			Badge:    "项目",
			Tags:     p.Tags,
		})
	}
	addGroup("project", "项目", projectItems, int(projectCount))

	// 4) 合集（系列）：标题/简介/标签命中。
	var seriesList []models.Series
	seriesQuery := a.DB.Model(&models.Series{}).
		Where("(title LIKE ? ESCAPE '!' OR description LIKE ? ESCAPE '!' OR tags LIKE ? ESCAPE '!')", like, like, like)
	var seriesCount int64
	seriesQuery.Count(&seriesCount)
	if err := seriesQuery.Order("created_at DESC, id DESC").Limit(globalGroupLimit).Find(&seriesList).Error; err != nil {
		fail(c, http.StatusInternalServerError, "搜索失败")
		return
	}
	seriesItems := make([]globalSearchResult, 0, len(seriesList))
	for _, s := range seriesList {
		seriesItems = append(seriesItems, globalSearchResult{
			ID:      s.ID,
			Kind:    "series",
			Title:   s.Title,
			Summary: clipRunesStr(s.Description, 120),
			URL:     "/series/" + itoaUint(s.ID),
			Badge:   "合集",
			Tags:    s.Tags,
		})
	}
	addGroup("series", "合集", seriesItems, int(seriesCount))

	// 5) 策展：只搜已过审的公开合集，标题/简介/标签命中。
	var collections []models.Collection
	colQuery := a.DB.Model(&models.Collection{}).
		Where("visibility = ? AND status = ?", "public", models.ModerationApproved).
		Where("(title LIKE ? ESCAPE '!' OR description LIKE ? ESCAPE '!' OR tags LIKE ? ESCAPE '!')", like, like, like)
	var colCount int64
	colQuery.Count(&colCount)
	if err := colQuery.Order("official DESC, updated_at DESC, id DESC").Limit(globalGroupLimit).Find(&collections).Error; err != nil {
		fail(c, http.StatusInternalServerError, "搜索失败")
		return
	}
	colItems := make([]globalSearchResult, 0, len(collections))
	for _, col := range collections {
		colItems = append(colItems, globalSearchResult{
			ID:      col.ID,
			Kind:    "collection",
			Title:   col.Title,
			Summary: clipRunesStr(col.Description, 120),
			URL:     "/collections/" + itoaUint(col.ID),
			Badge:   "策展",
			Tags:    col.Tags,
		})
	}
	addGroup("collection", "策展", colItems, int(colCount))

	// 6) 外链作品（人生轨迹 / 影音观止）：标题/摘要/标签命中，点开是七牛外链。
	var works []models.ExternalWork
	workQuery := a.DB.Model(&models.ExternalWork{}).Where("visible = ?", true).
		Where("(title LIKE ? ESCAPE '!' OR summary LIKE ? ESCAPE '!' OR tags LIKE ? ESCAPE '!')", like, like, like)
	var workCount int64
	workQuery.Count(&workCount)
	// 作品组读失败不该让整站搜索 500：退回该组为空，其它类型照常返回。
	// 失败多半是某行 tags 不是合法 JSON（历史写入用 map 更新未走 serializer）。
	if err := workQuery.Order("sort ASC, COALESCE(published_at, created_at) DESC, id DESC").Limit(globalGroupLimit).Find(&works).Error; err != nil {
		works = nil
		workCount = 0
	}
	workItems := make([]globalSearchResult, 0, len(works))
	for _, w := range works {
		badge := "人生轨迹"
		if w.Channel == models.WorkChannelWatch {
			badge = "影音观止"
		}
		workItems = append(workItems, globalSearchResult{
			ID:       w.ID,
			Kind:     "work",
			Title:    w.Title,
			Summary:  clipRunesStr(w.Summary, 120),
			URL:      w.SourceURL,
			External: true,
			Badge:    badge,
			Tags:     w.Tags,
		})
	}
	addGroup("work", "人生轨迹 / 影音观止", workItems, int(workCount))

	// 分组按命中数从多到少，让「最相关的类型」排在最前。
	sort.SliceStable(groups, func(i, j int) bool {
		return groups[i]["total"].(int) > groups[j]["total"].(int)
	})
	c.JSON(http.StatusOK, gin.H{"groups": groups, "total": total})
}

// kindLabelCN 给文档 kind 一个中文名，用作搜索结果徽标（与前端 kindLabel 同口径）。
func kindLabelCN(kind string) string {
	switch kind {
	case models.KindArticle:
		return "文章"
	case models.KindDoc:
		return "文档"
	case models.KindFAQ:
		return "问答"
	case models.KindReading:
		return "书单"
	case models.KindReport:
		return "报告"
	}
	return strings.ToUpper(kind)
}
