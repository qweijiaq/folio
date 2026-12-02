package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type tagCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// tagStats 统计标签云。hidden 由调用方传入，避免同一请求里重复构建可见性索引。
func (a *API) tagStats(limit int, kind string, hidden []uint) ([]tagCount, error) {
	var raw []string
	q := a.DB.Model(&models.Document{}).Where("status = ?", models.StatusPublished)
	if kind == models.KindArticle || kind == models.KindDoc {
		q = q.Where("kind = ?", kind)
	}
	if kind != models.KindArticle {
		if len(hidden) > 0 {
			q = q.Where("id NOT IN ?", hidden)
		}
		q = q.Where("search_hidden = ?", false)
	}
	// tags 是 serializer:json 的 text 列，历史数据里的 NULL 会让整次 Pluck 失败；
	// 失败要向上传，否则公开的标签云会静默变空。
	if err := q.Pluck("tags", &raw).Error; err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, s := range raw {
		var tags []string
		if err := json.Unmarshal([]byte(s), &tags); err != nil {
			continue
		}
		for _, t := range tags {
			counts[t]++
		}
	}
	items := make([]tagCount, 0, len(counts))
	for k, v := range counts {
		items = append(items, tagCount{Name: k, Count: v})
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
	return items, nil
}

func (a *API) Tags(c *gin.Context) {
	kind := strings.ToLower(strings.TrimSpace(c.Query("kind")))
	if kind != models.KindArticle && kind != models.KindDoc {
		kind = ""
	}
	items, err := a.tagStats(60, kind, a.hiddenDocIDs(nil))
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取标签失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *API) SiteHome(c *gin.Context) {
	var articles, docs, users int64
	hiddenDocs := a.hiddenDocIDs(nil)
	// 数据库故障不能渲染成“站点没有内容”：关键查询失败直接 5xx。
	loadFailed := func() {
		fail(c, http.StatusInternalServerError, "加载首页数据失败")
	}
	if err := a.DB.Model(&models.Document{}).Where("status = ? AND kind = ?", models.StatusPublished, models.KindArticle).Count(&articles).Error; err != nil {
		loadFailed()
		return
	}
	docQuery := a.DB.Model(&models.Document{}).Where("status = ? AND kind = ? AND search_hidden = ?", models.StatusPublished, models.KindDoc, false)
	if len(hiddenDocs) > 0 {
		docQuery = docQuery.Where("id NOT IN ?", hiddenDocs)
	}
	if err := docQuery.Count(&docs).Error; err != nil {
		loadFailed()
		return
	}
	if err := a.DB.Model(&models.User{}).Count(&users).Error; err != nil {
		loadFailed()
		return
	}
	var views int64
	if err := a.DB.Model(&models.Document{}).Where("status = ?", models.StatusPublished).
		Select("COALESCE(SUM(view_count), 0)").Scan(&views).Error; err != nil {
		loadFailed()
		return
	}

	authorSelect := func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}

	var featured models.Document
	// 只有真的没有文章（ErrRecordNotFound）才算“无头条”，查询错误要上报。
	if err := a.DB.Preload("Category").Preload("Author", authorSelect).
		Where("status = ? AND kind = ?", models.StatusPublished, models.KindArticle).
		Order("pinned DESC, COALESCE(published_at, created_at) DESC, id DESC").First(&featured).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		loadFailed()
		return
	}

	var recent []models.Document
	if err := a.DB.Preload("Category").Preload("Author", authorSelect).
		Where("status = ? AND kind = ?", models.StatusPublished, models.KindArticle).
		Order("COALESCE(published_at, created_at) DESC, id DESC").Limit(6).Find(&recent).Error; err != nil {
		loadFailed()
		return
	}

	var recentDocs []models.Document
	recentDocQuery := a.DB.Preload("Category").Preload("Author", authorSelect).
		Where("status = ? AND kind = ? AND search_hidden = ?", models.StatusPublished, models.KindDoc, false)
	if len(hiddenDocs) > 0 {
		recentDocQuery = recentDocQuery.Where("documents.id NOT IN ?", hiddenDocs)
	}
	// "最近更新"小部件按时间倒序取（与文档列表同口径）；旧的 view_count DESC
	// 语义是热度，会把陈旧但高阅读的内容长期钉在首页。
	if err := recentDocQuery.Order("COALESCE(published_at, created_at) DESC, id DESC").Limit(6).Find(&recentDocs).Error; err != nil {
		loadFailed()
		return
	}
	blankContent(recent)
	blankContent(recentDocs)

	var latestUsers []models.User
	if err := a.DB.Select("id", "username", "nickname", "bio", "role", "created_at").
		Order("id DESC").Limit(5).Find(&latestUsers).Error; err != nil {
		loadFailed()
		return
	}
	people := make([]userBrief, 0, len(latestUsers))
	for _, u := range latestUsers {
		people = append(people, toBrief(u))
	}

	// 可见性索引已经在上面算过，标签云直接复用，避免公开首页重复全表扫描。
	tags, err := a.tagStats(16, "", hiddenDocs)
	if err != nil {
		loadFailed()
		return
	}
	payload := gin.H{
		"site":   a.siteInfo(),
		"stats":  gin.H{"articles": articles, "docs": docs, "users": users, "views": views},
		"recent": recent,
		"docs":   recentDocs,
		"tags":   tags,
		"people": people,
	}
	if featured.ID != 0 {
		featured.Content = ""
		payload["featured"] = featured
	} else {
		payload["featured"] = nil
	}
	c.JSON(http.StatusOK, payload)
}
