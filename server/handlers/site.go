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

// readingMinutes 按 400 字/分钟估算阅读时长，最少 1 分钟。
// 首页卡片需要在 blankContent 之前用正文长度，所以必须在装载阶段算好随卡片带出。
func readingMinutes(content string) int {
	// 与 round(runeLen/400) 等价：四舍五入换算成整数除法，避免引入浮点误差。
	minutes := (runeLen(content) + 200) / 400
	if minutes < 1 {
		return 1
	}
	return minutes
}

// homeDocCard 组装首页文档卡片：显式列出前端消费的字段，不直接序列化
// models.Document。这样正文与附件永远不会进首页 payload，readingMinutes /
// reason 这类只属于首页的派生字段也有了固定落点。
func homeDocCard(doc models.Document) gin.H {
	card := gin.H{
		"id":             doc.ID,
		"kind":           doc.Kind,
		"title":          doc.Title,
		"abstract":       doc.Abstract,
		"tags":           doc.Tags,
		"status":         doc.Status,
		"private":        doc.Private,
		"pinned":         doc.Pinned,
		"createdAt":      doc.CreatedAt,
		"publishedAt":    doc.PublishedAt,
		"viewCount":      doc.ViewCount,
		"commentCount":   doc.CommentCount,
		"readingMinutes": readingMinutes(doc.Content),
		"author": gin.H{
			"id":       doc.Author.ID,
			"username": doc.Author.Username,
			"nickname": doc.Author.Nickname,
		},
	}
	if doc.Category != nil && doc.Category.ID != 0 {
		card["category"] = gin.H{"id": doc.Category.ID, "name": doc.Category.Name}
	}
	return card
}

// curatedReason 是「推荐先读」的一句话理由：优先截取摘要前 60 字；
// 没有摘要时退回标签拼接（「标签 A · 标签 B」），让每张卡始终有一行可读的推荐语。
func curatedReason(doc models.Document) string {
	if reason := clipText(trim(doc.Abstract), 60); reason != "" {
		return reason
	}
	tags := make([]string, 0, len(doc.Tags))
	for _, tag := range doc.Tags {
		if trimmed := trim(tag); trimmed != "" {
			tags = append(tags, trimmed)
		}
		if len(tags) == 3 {
			break
		}
	}
	if len(tags) == 0 {
		return ""
	}
	return "涉及 " + strings.Join(tags, " · ")
}

// tagStats 统计标签云。hidden 由调用方传入，避免同一请求里重复构建可见性索引。
func (a *API) tagStats(limit int, kind string, hidden []uint) ([]tagCount, error) {
	var raw []string
	q := a.DB.Model(&models.Document{}).Where("status = ?", models.StatusPublished)
	if models.IsCoreKind(kind) {
		q = q.Where("kind = ?", kind)
	} else {
		// 无 kind 或非法 kind 时收敛到文章+文档：资源型 kind 的标签不进公共标签云。
		q = q.Where("kind IN ?", models.CoreKinds())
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

// Tags 返回站点标签及使用次数。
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

// clock 返回首页缓存判断过期所用的当前时间。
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
	if err := a.DB.Model(&models.Document{}).Where("status = ? AND kind IN ?", models.StatusPublished, models.CoreKinds()).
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
		Order(homeArticleOrder + ", COALESCE(published_at, created_at) DESC, id DESC").First(&featured).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	var recent []models.Document
	if err := a.DB.Preload("Category").Preload("Author", authorSelect).
		Where("status = ? AND kind = ?", models.StatusPublished, models.KindArticle).
		Order("COALESCE(published_at, created_at) DESC, id DESC").Limit(6).Find(&recent).Error; err != nil {
		return nil, err
	}

	// curated 是「推荐先读」：置顶优先、热度其次，只排除已占据 hero 的置顶文章。
	// 不在这里排除 recent：小站（文章 ≤ 6 篇）的 recent 会覆盖全部文章，
	// 后端排除等于把整个推荐层吞掉。两层的重叠由前端 dedupeRecent 处理。
	// 不足 3 篇时如实返回（不补位）。
	curatedQuery := a.DB.Preload("Category").Preload("Author", authorSelect).
		Where("status = ? AND kind = ?", models.StatusPublished, models.KindArticle)
	if featured.ID != 0 {
		curatedQuery = curatedQuery.Where("id != ?", featured.ID)
	}
	var curatedDocs []models.Document
	if err := curatedQuery.Order("pinned DESC, view_count DESC, COALESCE(published_at, created_at) DESC, id DESC").
		Limit(3).Find(&curatedDocs).Error; err != nil {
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

	// 卡片必须在 blankContent 之前组装：readingMinutes 依赖正文长度。
	// 组装后的卡片不再持有 Content/Attachments，正文不会进首页 payload。
	recentCards := make([]gin.H, 0, len(recent))
	for _, doc := range recent {
		recentCards = append(recentCards, homeDocCard(doc))
	}
	curatedCards := make([]gin.H, 0, len(curatedDocs))
	for _, doc := range curatedDocs {
		card := homeDocCard(doc)
		card["reason"] = curatedReason(doc)
		curatedCards = append(curatedCards, card)
	}
	blankContent(recentDocs)

	// 可见性索引已经在上面算过，标签云直接复用，避免公开首页重复全表扫描。
	tags, err := a.tagStats(16, "", hiddenDocs)
	if err != nil {
		return nil, err
	}
	startYear, lastUpdated, err := a.homeTimeRange(hiddenDocs)
	if err != nil {
		return nil, err
	}
	// 首页项目墙只取前 4 条：排序口径与 /api/projects 一致（代表作优先、
	// 人工排序其次），且只展示公开的在做条目。归档项目（哪怕是代表作）属于
	// 项目墙的历史分组，不是访客第一眼该看到的东西，不进首页。
	// 项目本身没有正文，直接带整条记录。
	homeProjects := make([]models.Project, 0, 4)
	if err := a.DB.Where("visible = ? AND status = ?", true, models.ProjectStatusActive).
		Order(projectOrder).
		Limit(4).Find(&homeProjects).Error; err != nil {
		return nil, err
	}
	// 站主显式填了「开始写作年份」就以它为准；留空（0）才按最早内容推断——
	// 迁移过来的老站内容年份未必等于作者真正开始写的那一年。
	site := a.siteInfo()
	if owner, ok := site["owner"].(gin.H); ok {
		if since := int(numberFrom(owner["since"])); since > 0 {
			startYear = since
		}
	}
	// 用户的「最近加入」列表已从首页下线（门面叙事不留社交尾巴），不再查库。
	payload := gin.H{
		"site": site,
		"stats": gin.H{
			"articles": articles, "docs": docs, "users": users, "views": views,
			"startYear": startYear, "lastUpdated": lastUpdated,
		},
		"recent":   recentCards,
		"curated":  curatedCards,
		"projects": homeProjects,
		"docs":     recentDocs,
		"tags":     tags,
	}
	if featured.ID != 0 {
		payload["featured"] = homeDocCard(featured)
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
		Where("status = ? AND kind IN ? AND (kind <> ? OR search_hidden = ?)",
			models.StatusPublished, models.CoreKinds(), models.KindDoc, false)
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

// SiteHome 汇总首页所需内容并缓存结果。
func (a *API) SiteHome(c *gin.Context) {
	payload, err := a.homeData(nil)
	// 数据库故障不能渲染成“站点没有内容”：关键查询失败直接 5xx。
	if err != nil {
		fail(c, http.StatusInternalServerError, "加载首页数据失败")
		return
	}
	c.JSON(http.StatusOK, payload)
}
