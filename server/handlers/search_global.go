package handlers

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 全站搜索：文章类（documents）之外，把项目和合集也纳入。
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
	Kind     string   `json:"kind"` // document/project/series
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

	groups := make([]gin.H, 0, 3)
	total := 0
	matchQuery := func(query *gorm.DB, cols ...string) *gorm.DB {
		cond, args := likeMatchWhere([]string{keyword}, cols...)
		return query.Where(cond, args...)
	}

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

	// 完整搜索页另用 /search 获取按相关度排序的正文，避免重复查询。
	if c.Query("resources") != "1" {
		var docs []models.Document
		docQuery := matchQuery(a.DB.Model(&models.Document{}).
			Where("status = ? AND search_hidden = ?", models.StatusPublished, false).
			Where("kind IN ?", models.ContentKinds()), "title", "abstract", "tags")
		if hidden := a.hiddenDocIDs(currentUser(c)); len(hidden) > 0 {
			docQuery = docQuery.Where("id NOT IN ?", hidden)
		}
		var docCount int64
		if err := docQuery.Count(&docCount).Error; err != nil {
			fail(c, http.StatusInternalServerError, "搜索失败")
			return
		}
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
	}
	page, _ := pageParams(c)
	offset := func(kind string) int {
		if c.Query("group") == kind {
			return (page - 1) * globalGroupLimit
		}
		return 0
	}

	// 2) 项目：标题/简介/结果/标签命中，已公开。
	var projects []models.Project
	projectQuery := matchQuery(a.DB.Model(&models.Project{}).Where("visible = ?", true),
		"title", "summary", "outcome", "tags")
	var projectCount int64
	if err := projectQuery.Count(&projectCount).Error; err != nil {
		fail(c, http.StatusInternalServerError, "搜索失败")
		return
	}
	if err := projectQuery.Order(projectOrder).Offset(offset("project")).Limit(globalGroupLimit).Find(&projects).Error; err != nil {
		fail(c, http.StatusInternalServerError, "搜索失败")
		return
	}
	projectItems := make([]globalSearchResult, 0, len(projects))
	for _, p := range projects {
		url := p.URL
		external := false
		if url == "" {
			// 没有外链的项目落到项目墙（卡片本身也在那页可看）。
			url = "/#projects"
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

	// 3) 合集（系列）：标题/简介/标签命中。
	var seriesList []models.Series
	seriesQuery := matchQuery(a.DB.Model(&models.Series{}), "title", "description", "tags")
	var seriesCount int64
	if err := seriesQuery.Count(&seriesCount).Error; err != nil {
		fail(c, http.StatusInternalServerError, "搜索失败")
		return
	}
	if err := seriesQuery.Order("created_at DESC, id DESC").Offset(offset("series")).Limit(globalGroupLimit).Find(&seriesList).Error; err != nil {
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
			URL:     "/series/" + strconv.FormatUint(uint64(s.ID), 10),
			Badge:   "合集",
			Tags:    s.Tags,
		})
	}
	addGroup("series", "合集", seriesItems, int(seriesCount))

	// 分组按命中数从多到少，让「最相关的类型」排在最前。
	sort.SliceStable(groups, func(i, j int) bool {
		return groups[i]["total"].(int) > groups[j]["total"].(int)
	})
	c.JSON(http.StatusOK, gin.H{"groups": groups, "total": total, "pageSize": globalGroupLimit})
}

// kindLabelCN 给文档 kind 一个中文名，用作搜索结果徽标（与前端 kindLabel 同口径）。
func kindLabelCN(kind string) string {
	switch kind {
	case models.KindArticle:
		return "文章"
	case models.KindDoc:
		return "文档"
	}
	return strings.ToUpper(kind)
}

func clipRunesStr(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
