package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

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

// 首页数据缓存时长。首页是公开的高频端点：浏览器条件请求（If-None-Match → 304）
// 与爬虫每次都要重算整页，而一次 homeData 是十余条查询。10 秒是「个人站可接受的
// 陈旧度」与「回访/爬虫几乎全命中」的折中。
const homeCacheTTL = 10 * time.Second

// homeCache 缓存匿名视图的首页数据。payload 命中后由调用方共享读取：
// SiteHome 只做序列化、首屏直出只做渲染与 json.Marshal，任何调用方都不得改写
// get 返回的 map（包括其中的切片和结构体），否则会污染其它请求看到的首页。
type homeCache struct {
	mu      sync.Mutex
	payload gin.H
	at      time.Time
	// now 仅供测试注入时钟，nil 时使用 time.Now。
	now func() time.Time
}

func (h *homeCache) clock() time.Time {
	if h.now != nil {
		return h.now()
	}
	return time.Now()
}

// get 返回未过期的首页数据。
func (h *homeCache) get() (gin.H, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.payload == nil {
		return nil, false
	}
	if h.clock().Sub(h.at) >= homeCacheTTL {
		return nil, false
	}
	return h.payload, true
}

// put 记录一次成功的装载结果。
func (h *homeCache) put(payload gin.H) {
	if payload == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.payload = payload
	h.at = h.clock()
}

// invalidate 丢弃缓存，让下一次读取重新查询。
func (h *homeCache) invalidate() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.payload = nil
}

// homeData 装载首页全部数据。SiteHome（JSON）与首屏直出（home_shell.go）共用，
// 两者的错误语义完全一致：任何一次关键查询失败都向上返回，由调用方决定回落方式。
// 匿名视图（viewer == nil）走 10 秒缓存：回访的 304 请求因此不再产生任何查询；
// 登录视图取决于查看者的可见性，命中率低，直接查库。
func (a *API) homeData(viewer *models.User) (gin.H, error) {
	if viewer == nil {
		if cached, ok := a.home.get(); ok {
			return cached, nil
		}
	}
	payload, err := a.loadHomeData(viewer)
	if err != nil {
		// 失败不写缓存：数据库瞬时故障不应被缓存成 10 秒的「站点没有内容」。
		return nil, err
	}
	if viewer == nil {
		a.home.put(payload)
	}
	return payload, nil
}

// loadHomeData 是未缓存的装载实现。
func (a *API) loadHomeData(viewer *models.User) (gin.H, error) {
	var articles, docs, users, views int64
	hiddenDocs := a.hiddenDocIDs(viewer)
	if err := a.DB.Model(&models.Document{}).Where("status = ? AND kind = ?", models.StatusPublished, models.KindArticle).Count(&articles).Error; err != nil {
		return nil, err
	}
	docQuery := a.DB.Model(&models.Document{}).Where("status = ? AND kind = ? AND search_hidden = ?", models.StatusPublished, models.KindDoc, false)
	if len(hiddenDocs) > 0 {
		docQuery = docQuery.Where("id NOT IN ?", hiddenDocs)
	}
	if err := docQuery.Count(&docs).Error; err != nil {
		return nil, err
	}
	if err := a.DB.Model(&models.User{}).Count(&users).Error; err != nil {
		return nil, err
	}
	if err := a.DB.Model(&models.Document{}).Where("status = ?", models.StatusPublished).
		Select("COALESCE(SUM(view_count), 0)").Scan(&views).Error; err != nil {
		return nil, err
	}

	authorSelect := func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}

	var featured models.Document
	// 只有真的没有文章（ErrRecordNotFound）才算“无头条”，查询错误要上报。
	if err := a.DB.Preload("Category").Preload("Author", authorSelect).
		Where("status = ? AND kind = ?", models.StatusPublished, models.KindArticle).
		Order("pinned DESC, COALESCE(published_at, created_at) DESC, id DESC").First(&featured).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	var recent []models.Document
	if err := a.DB.Preload("Category").Preload("Author", authorSelect).
		Where("status = ? AND kind = ?", models.StatusPublished, models.KindArticle).
		Order("COALESCE(published_at, created_at) DESC, id DESC").Limit(6).Find(&recent).Error; err != nil {
		return nil, err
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
		return nil, err
	}
	blankContent(recent)
	blankContent(recentDocs)

	var latestUsers []models.User
	if err := a.DB.Select("id", "username", "nickname", "bio", "role", "created_at").
		Order("id DESC").Limit(5).Find(&latestUsers).Error; err != nil {
		return nil, err
	}
	people := make([]userBrief, 0, len(latestUsers))
	for _, u := range latestUsers {
		people = append(people, toBrief(u))
	}

	// 可见性索引已经在上面算过，标签云直接复用，避免公开首页重复全表扫描。
	tags, err := a.tagStats(16, "", hiddenDocs)
	if err != nil {
		return nil, err
	}
	startYear, lastUpdated, err := a.homeTimeRange(hiddenDocs)
	if err != nil {
		return nil, err
	}
	payload := gin.H{
		"site": a.siteInfo(),
		"stats": gin.H{
			"articles": articles, "docs": docs, "users": users, "views": views,
			"startYear": startYear, "lastUpdated": lastUpdated,
		},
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
	return payload, nil
}

// homeTimeRange 返回站点时间跨度：最早发布文章的年份（无文章时取当前年），
// 以及全站最新发布时间（ISO 串，无内容时为 nil）。两次单行查询比聚合扫描更可移植，
// SQLite 与 MySQL 对 MAX(时间列) 的扫描类型不一致。
func (a *API) homeTimeRange(hiddenDocs []uint) (int, any, error) {
	year := time.Now().Year()
	var earliest []models.Document
	if err := a.DB.Select("published_at", "created_at").
		Where("status = ? AND kind = ?", models.StatusPublished, models.KindArticle).
		Order("COALESCE(published_at, created_at) ASC, id ASC").Limit(1).Find(&earliest).Error; err != nil {
		return year, nil, err
	}
	if len(earliest) > 0 {
		at := earliest[0].CreatedAt
		if earliest[0].PublishedAt != nil {
			at = *earliest[0].PublishedAt
		}
		if !at.IsZero() {
			year = at.Year()
		}
	}

	q := a.DB.Select("published_at", "created_at").
		Where("status = ? AND (kind = ? OR (kind = ? AND search_hidden = ?))",
			models.StatusPublished, models.KindArticle, models.KindDoc, false)
	if len(hiddenDocs) > 0 {
		q = q.Where("id NOT IN ?", hiddenDocs)
	}
	var latest []models.Document
	if err := q.Order("COALESCE(published_at, created_at) DESC, id DESC").Limit(1).Find(&latest).Error; err != nil {
		return year, nil, err
	}
	if len(latest) == 0 {
		return year, nil, nil
	}
	at := latest[0].CreatedAt
	if latest[0].PublishedAt != nil {
		at = *latest[0].PublishedAt
	}
	if at.IsZero() {
		return year, nil, nil
	}
	return year, at.UTC().Format(time.RFC3339), nil
}

func (a *API) SiteHome(c *gin.Context) {
	payload, err := a.homeData(nil)
	// 数据库故障不能渲染成“站点没有内容”：关键查询失败直接 5xx。
	if err != nil {
		fail(c, http.StatusInternalServerError, "加载首页数据失败")
		return
	}
	c.JSON(http.StatusOK, payload)
}
