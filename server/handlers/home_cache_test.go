package handlers

import (
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"folio/server/config"
	"folio/server/db"
	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// TestHomeCacheExpiry 直接验证缓存结构的命中/过期/失效语义（注入时钟，不等真实 TTL）。
func TestHomeCacheExpiry(t *testing.T) {
	var c homeCache
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }

	if _, ok := c.get(); ok {
		t.Fatal("空缓存不应命中")
	}
	payload := gin.H{"stats": 1}
	c.put(payload)

	got, ok := c.get()
	if !ok {
		t.Fatal("刚写入的缓存应命中")
	}
	if reflect.ValueOf(got).Pointer() != reflect.ValueOf(payload).Pointer() {
		t.Fatal("命中应返回同一份 payload 引用（只读共享）")
	}

	now = now.Add(homeCacheTTL - time.Millisecond)
	if _, ok := c.get(); !ok {
		t.Fatal("TTL 内应命中")
	}
	now = now.Add(time.Millisecond)
	if _, ok := c.get(); ok {
		t.Fatal("达到 TTL 后应过期")
	}

	c.put(payload)
	c.invalidate()
	if _, ok := c.get(); ok {
		t.Fatal("invalidate 后不应命中")
	}

	// 装载失败时调用方不写缓存：nil payload 也不能变成“命中空首页”。
	c.put(nil)
	if _, ok := c.get(); ok {
		t.Fatal("put(nil) 不应写入缓存")
	}
}

// newCacheTestAPI 起一个隔离的文件型 SQLite 库（不与其它测试共享内存库）。
func newCacheTestAPI(t *testing.T) *API {
	t.Helper()
	cfg := config.Config{
		Secret:   "test-secret",
		DBDriver: "sqlite",
		DBPath:   filepath.Join(t.TempDir(), "home-cache.db"),
	}
	gdb, err := db.Open(cfg)
	if err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := gdb.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return New(gdb, cfg, nil)
}

// countQueries 统计之后的 Query/Row 回调次数（Count/Find 走 Query，SUM 走 Row）。
func countQueries(gdb *gorm.DB) *atomic.Int64 {
	var n atomic.Int64
	bump := func(*gorm.DB) { n.Add(1) }
	gdb.Callback().Query().Before("gorm:query").Register("test:count_query", bump)
	gdb.Callback().Row().Before("gorm:row").Register("test:count_row", bump)
	return &n
}

func publishArticle(t *testing.T, api *API, authorID uint, title string) {
	t.Helper()
	doc := models.Document{
		Kind: models.KindArticle, Title: title, Content: "正文", Status: models.StatusPublished, AuthorID: authorID,
		// tags 是 serializer:json 的 text 列，nil 会被存成 NULL 让标签云 Pluck 失败。
		Tags: []string{},
	}
	if err := api.DB.Create(&doc).Error; err != nil {
		t.Fatalf("创建文章失败: %v", err)
	}
}

func homeStatsArticles(t *testing.T, payload gin.H) int64 {
	t.Helper()
	stats, ok := payload["stats"].(gin.H)
	if !ok {
		t.Fatalf("payload 缺少 stats: %#v", payload)
	}
	articles, ok := stats["articles"].(int64)
	if !ok {
		t.Fatalf("stats.articles 类型异常: %#v", stats)
	}
	return articles
}

// TestHomeDataCacheSkipsQueries 验证匿名首页第二次装载不产生任何查询，
// 且 TTL 过期后重新查库拿到新数据——条件请求（304）路径的 homeData 成本为 0。
func TestHomeDataCacheSkipsQueries(t *testing.T) {
	api := newCacheTestAPI(t)
	author := models.User{Username: "cacheauthor", Nickname: "缓存作者", Password: "x", Role: models.RoleAdmin}
	if err := api.DB.Create(&author).Error; err != nil {
		t.Fatalf("创建作者失败: %v", err)
	}
	publishArticle(t, api, author.ID, "缓存首篇")

	now := time.Now()
	api.home.now = func() time.Time { return now }
	queries := countQueries(api.DB)

	first, err := api.homeData(nil)
	if err != nil {
		t.Fatalf("首次装载首页失败: %v", err)
	}
	afterFirst := queries.Load()
	if afterFirst == 0 {
		t.Fatal("首次装载应产生查询（确认计数器有效）")
	}
	t.Logf("首次匿名装载查询数: %d", afterFirst)

	second, err := api.homeData(nil)
	if err != nil {
		t.Fatalf("二次装载首页失败: %v", err)
	}
	if got := queries.Load(); got != afterFirst {
		t.Fatalf("TTL 内第二次装载不应新增查询: %d -> %d", afterFirst, got)
	}
	if reflect.ValueOf(first).Pointer() != reflect.ValueOf(second).Pointer() {
		t.Fatal("缓存命中应返回同一份 payload 引用")
	}

	// TTL 内新增的文章不可见：证明第二次确实走了缓存，而不是「查询数恰好没变」。
	publishArticle(t, api, author.ID, "缓存窗口内新增")
	stale, err := api.homeData(nil)
	if err != nil {
		t.Fatalf("TTL 内再次装载失败: %v", err)
	}
	if articles := homeStatsArticles(t, stale); articles != 1 {
		t.Fatalf("TTL 内应看到缓存的旧计数 1，实际 %d", articles)
	}

	// 越过 TTL：重新查库，新文章计入。
	now = now.Add(homeCacheTTL)
	fresh, err := api.homeData(nil)
	if err != nil {
		t.Fatalf("TTL 过期后装载失败: %v", err)
	}
	if got := queries.Load(); got <= afterFirst {
		t.Fatalf("TTL 过期后应重新查询，实际计数仍为 %d", got)
	}
	if articles := homeStatsArticles(t, fresh); articles != 2 {
		t.Fatalf("过期后应看到新计数 2，实际 %d", articles)
	}
}

// TestHomeDataLoggedInNotCached 验证登录视图不写匿名缓存（可见性因人而异）。
func TestHomeDataLoggedInNotCached(t *testing.T) {
	api := newCacheTestAPI(t)
	author := models.User{Username: "loggedauthor", Nickname: "登录作者", Password: "x", Role: models.RoleAdmin}
	if err := api.DB.Create(&author).Error; err != nil {
		t.Fatalf("创建作者失败: %v", err)
	}
	publishArticle(t, api, author.ID, "登录视图文章")

	if _, err := api.homeData(&author); err != nil {
		t.Fatalf("登录视图装载失败: %v", err)
	}
	if _, ok := api.home.get(); ok {
		t.Fatal("登录视图不应写入匿名缓存")
	}
}
