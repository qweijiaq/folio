package handlers_test

import (
	"encoding/json"
	"folio/server/models"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"
)

// TestHomeSSRShell 验证 / 的首屏由 Go 直出：hero 骨架、站名、boot JSON 都在，
// 且恶意标题无法闭合 script 标签（序列化后 < > & 被转义成 \\u003c 等）。
func TestHomeSSRShell(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "shellowner")
	evil := `恶意</script><script>alert(1)</script>`
	for _, title := range []string{"首屏直出文章", evil} {
		status, created := s.do(t, "POST", "/api/docs", token, map[string]any{
			"kind": "article", "title": title, "abstract": "摘要文本", "content": "正文", "status": "published",
		})
		if status != http.StatusCreated {
			t.Fatalf("创建文章失败: %d %v", status, created)
		}
	}

	engine := homeTestEngine(t, s)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/", nil)
	req.Host = "example.com"
	engine.ServeHTTP(rec, req)
	page := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("首页应返回 200，实际 %d", rec.Code)
	}
	if !strings.Contains(page, `class="container frontpage"`) {
		t.Fatalf("首屏应包含 frontpage 骨架: %s", page)
	}
	if !strings.Contains(page, "测试站") {
		t.Fatalf("首屏应包含站名: %s", page)
	}
	if !strings.Contains(page, `id="folio-boot"`) {
		t.Fatalf("首页应注入 boot 数据: %s", page)
	}
	if strings.Contains(page, evil) {
		t.Fatalf("恶意标题必须被转义，不能原样出现: %s", page)
	}
	if strings.Contains(page, "</script><script>alert(1)") {
		t.Fatalf("页面中不应出现裸 </script><script> 序列: %s", page)
	}

	start := strings.Index(page, `id="folio-boot"`)
	if start < 0 {
		t.Fatalf("找不到 boot 脚本")
	}
	open := strings.Index(page[start:], ">")
	if open < 0 {
		t.Fatalf("boot 脚本缺少结束尖括号")
	}
	rest := page[start+open+1:]
	end := strings.Index(rest, "</script>")
	if end < 0 {
		t.Fatalf("boot 脚本缺少闭合标签")
	}
	// HTML 和引导数据只包含公开卡片。
	var boot struct {
		Site map[string]any `json:"site"`
		Home struct {
			Articles []map[string]any `json:"articles"`
		} `json:"home"`
	}
	if err := json.Unmarshal([]byte(rest[:end]), &boot); err != nil {
		t.Fatalf("boot JSON 不合法: %v (%s)", err, rest[:end])
	}
	if boot.Site["name"] != "测试站" {
		t.Fatalf("boot 中站名异常: %v", boot.Site["name"])
	}
	if len(boot.Home.Articles) != 2 || !strings.Contains(page[:start], "首屏直出文章") {
		t.Fatal("首页缺少文章")
	}
	for _, article := range boot.Home.Articles {
		for _, key := range []string{"content", "draftContent", "attachments", "draftTitle"} {
			if _, ok := article[key]; ok {
				t.Fatalf("首屏不应包含 %s", key)
			}
		}
	}
	if strings.Contains(rest[:end], "</script>") {
		t.Fatalf("boot JSON 内部不应含裸 </script>")
	}
}

// TestHomeShellInjectable 验证只有 / 注入首屏骨架，其它 SPA 路由保持原始 index。
func TestHomeShellInjectable(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "shellowner2")
	status, created := s.do(t, "POST", "/api/docs", token, map[string]any{
		"kind": "article", "title": "可注入测试文章", "content": "正文", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建文章失败: %d %v", status, created)
	}

	engine := homeTestEngine(t, s)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/docs", nil)
	req.Host = "example.com"
	engine.ServeHTTP(rec, req)
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("/docs 应返回 200，实际 %d", rec.Code)
	}
	if strings.Contains(body, "hero-copy") || strings.Contains(body, `id="folio-boot"`) {
		t.Fatalf("非首页不应注入首屏骨架: %s", body)
	}
}

// TestHomeConditionalRequestSkipsQueries 验证回访的 304 路径不再查库：
// 首页数据 10 秒缓存命中后，条件请求只剩「渲染 → 比对 ETag」。
func TestHomeConditionalRequestSkipsQueries(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "condowner")
	status, created := s.do(t, "POST", "/api/docs", token, map[string]any{
		"kind": "article", "title": "条件请求文章", "abstract": "摘要", "content": "正文", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建文章失败: %d %v", status, created)
	}

	engine := homeTestEngine(t, s)
	fetch := func(etag string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/", nil)
		req.Host = "example.com"
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		engine.ServeHTTP(rec, req)
		return rec
	}

	// 只统计 documents 表的查询：那是首页数据的主体（统计、置顶、最近、标签、时间跨度）。
	// site_setting 的读取已由进程内短 TTL 缓存承接，不在本次计数范围内。
	var queries atomic.Int64
	countDoc := func(db *gorm.DB) {
		if _, ok := db.Statement.Model.(*models.Document); ok {
			queries.Add(1)
		}
	}
	s.api.DB.Callback().Query().Before("gorm:query").Register("test:count_home_query", countDoc)
	s.api.DB.Callback().Row().Before("gorm:row").Register("test:count_home_row", countDoc)

	first := fetch("")
	etag := first.Header().Get("ETag")
	if first.Code != http.StatusOK || etag == "" {
		t.Fatalf("首次首页应 200 且带 ETag，实际 %d ETag=%q", first.Code, etag)
	}
	// 首次装载公开内容，条件请求复用同一份快照。
	warm := queries.Load()
	if warm == 0 {
		t.Fatalf("首页应查询公开内容，实际 %d", warm)
	}

	second := fetch(etag)
	if second.Code != http.StatusNotModified {
		t.Fatalf("条件请求应 304，实际 %d", second.Code)
	}
	if got := queries.Load(); got != warm {
		t.Fatalf("缓存命中时条件请求不应新增查询: %d -> %d", warm, got)
	}
	// 数据仍然完整：304 只是省传输，页面内容由缓存渲染后比对 ETag。
	third := fetch("")
	if third.Code != http.StatusOK || !strings.Contains(third.Body.String(), "frontpage") {
		t.Fatalf("缓存命中的首页仍应直出 frontpage 骨架: %d", third.Code)
	}
}

// TestHomeCurated 验证首页「推荐先读」的取数规则：置顶优先、热度其次、
// 排除 hero 已占用的置顶文章，且不足 3 篇时如实返回（不补位、不重复）。
// 同时覆盖 Step 6 的阅读时长：正文越长分钟数越大，空正文也至少 1 分钟。
func TestHomeCurated(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "curatedowner")

	create := func(body map[string]any) uint {
		t.Helper()
		status, data := s.do(t, "POST", "/api/docs", ownerToken, body)
		if status != http.StatusCreated {
			t.Fatalf("创建内容失败: %d %v", status, data)
		}
		return uint(number(obj(data, "doc")["id"]))
	}

	// 置顶文章占据 hero，必须从 curated 里排除。
	pinnedID := create(map[string]any{
		"kind": "article", "title": "置顶第一篇", "abstract": "这是置顶文章的摘要。",
		"content": strings.Repeat("正", 800), "status": "published", "pinned": true,
	})
	hotID := create(map[string]any{
		"kind": "article", "title": "高热度文章", "abstract": "热度第二高的文章摘要。",
		"content": strings.Repeat("文", 1600), "status": "published",
	})
	plainID := create(map[string]any{
		"kind": "article", "title": "普通文章", "tags": []string{"Go", "工程实践"},
		"content": "短正文。", "status": "published",
	})

	for _, suffix := range []string{"", "&sort=likes"} {
		code, result := s.do(t, "GET", "/api/docs?kind=article"+suffix, "", nil)
		articles := list(result, "items")
		if code != http.StatusOK || len(articles) == 0 || uint(number(articles[0].(map[string]any)["id"])) != pinnedID {
			t.Fatalf("文章列表应优先显示手动置顶内容: %d %v", code, result)
		}
	}

	status, home := s.do(t, "GET", "/api/site", "", nil)
	if status != http.StatusOK {
		t.Fatalf("读取首页失败: %d %v", status, home)
	}

	curated := list(home, "curated")
	if len(curated) != 2 {
		t.Fatalf("curated 应如实返回 2 篇（不足 3 篇不补位），实际 %d: %v", len(curated), curated)
	}
	ids := []uint{}
	for _, item := range curated {
		card := item.(map[string]any)
		if uint(number(card["id"])) == pinnedID {
			t.Fatalf("curated 不应包含 hero 的置顶文章: %v", curated)
		}
		if _, ok := card["content"]; ok {
			t.Fatalf("首页卡片不应带正文: %v", card)
		}
		if reason, _ := card["reason"].(string); reason == "" {
			t.Fatalf("curated 每项都应有推荐理由: %v", card)
		}
		if minutes := number(card["readingMinutes"]); minutes < 1 {
			t.Fatalf("阅读时长至少 1 分钟，实际 %v: %v", minutes, card)
		}
		ids = append(ids, uint(number(card["id"])))
	}
	// 热度排序：无置顶可竞争时，view_count 决定次序；同热度回落时间。这里刚创建，
	// view_count 都是 0，只断言集合与 pinned 排除，其余由下面的热度用例覆盖。
	set := map[uint]bool{}
	for _, id := range ids {
		set[id] = true
	}
	if !set[hotID] || !set[plainID] {
		t.Fatalf("curated 应包含其余两篇已发布文章，实际 %v", ids)
	}

	// 阅读时长：800 字 → 2 分钟，1600 字 → 4 分钟，短正文 → 1 分钟。
	featured := obj(home, "featured")
	if featured == nil || number(featured["readingMinutes"]) != 2 {
		t.Fatalf("置顶卡阅读时长应为 2 分钟: %v", featured)
	}
	for _, item := range curated {
		card := item.(map[string]any)
		switch uint(number(card["id"])) {
		case hotID:
			if got := number(card["readingMinutes"]); got != 4 {
				t.Fatalf("1600 字正文应为 4 分钟，实际 %v", got)
			}
		case plainID:
			if got := number(card["readingMinutes"]); got != 1 {
				t.Fatalf("短正文应回落为 1 分钟，实际 %v", got)
			}
		}
	}
}

// TestHomeCuratedRanksByPinnedThenViews 验证排序口径：置顶之外按 view_count DESC，
// 且热度过高也不能把 hero 的置顶文章再塞回 curated。
func TestHomeCuratedRanksByPinnedThenViews(t *testing.T) {
	s := newTestAPI(t)
	_, authorID := s.register(t, "curatedrank")
	seed := func(title string, views int, pinned bool) models.Document {
		doc := models.Document{
			Kind: models.KindArticle, Title: title, Abstract: title + " 的摘要。",
			Content: "正文", Tags: []string{}, Status: models.StatusPublished,
			AuthorID: authorID, ViewCount: views, Pinned: pinned,
		}
		if err := s.api.DB.Create(&doc).Error; err != nil {
			t.Fatalf("创建文章失败: %v", err)
		}
		return doc
	}
	pinned := seed("置顶且最热", 999, true)
	second := seed("次热", 50, false)
	third := seed("第三热", 40, false)
	seed("冷门", 1, false)

	status, home := s.do(t, "GET", "/api/site", "", nil)
	if status != http.StatusOK {
		t.Fatalf("读取首页失败: %d", status)
	}
	curated := list(home, "curated")
	if len(curated) != 3 {
		t.Fatalf("curated 应取满 3 篇，实际 %d", len(curated))
	}
	for i, want := range []uint{second.ID, third.ID} {
		if got := uint(number(curated[i].(map[string]any)["id"])); got != want {
			t.Fatalf("curated 第 %d 位应为 %d（按热度倒序），实际 %d", i, want, got)
		}
	}
	for _, item := range curated {
		if uint(number(item.(map[string]any)["id"])) == pinned.ID {
			t.Fatalf("置顶文章已在 hero，不应重复出现在 curated")
		}
	}
}

// TestHomeCuratedOverlapsRecent 固化「后端不去重」的裁定：curated 与 recent 允许
// 同一篇同时出现，去重交给前端 dedupeRecent（见 web/src/utils/home.js）。
// 小站（文章 ≤ 6 篇）若在后端排除 recent，推荐层会被整层吞掉。
func TestHomeCuratedOverlapsRecent(t *testing.T) {
	s := newTestAPI(t)
	_, authorID := s.register(t, "curateddedupe")
	base := time.Now().Add(-24 * time.Hour)
	seed := func(title string, views int, pinned bool, age time.Duration) models.Document {
		published := base.Add(-age)
		doc := models.Document{
			Kind: models.KindArticle, Title: title, Abstract: title + " 的摘要。",
			Content: "正文", Tags: []string{}, Status: models.StatusPublished,
			AuthorID: authorID, ViewCount: views, Pinned: pinned, PublishedAt: &published,
		}
		if err := s.api.DB.Create(&doc).Error; err != nil {
			t.Fatalf("创建文章失败: %v", err)
		}
		return doc
	}
	// hero 占位：置顶且最新，必须从 curated 排除。
	featured := seed("置顶", 0, true, 0)
	// 重叠候选：热度最高且是最新的非置顶文章，recent 与 curated 都会先命中它。
	overlap := seed("既该读又刚写", 900, false, time.Hour)
	// 其余两篇填满 curated 的 3 个名额（同时也是 recent 的成员）。
	second := seed("次热", 80, false, 2*time.Hour)
	third := seed("第三热", 70, false, 3*time.Hour)

	status, home := s.do(t, "GET", "/api/site", "", nil)
	if status != http.StatusOK {
		t.Fatalf("读取首页失败: %d", status)
	}
	recentIDs := map[uint]bool{}
	for _, item := range list(home, "recent") {
		recentIDs[uint(number(item.(map[string]any)["id"]))] = true
	}
	if !recentIDs[overlap.ID] || !recentIDs[second.ID] || !recentIDs[third.ID] {
		t.Fatalf("三篇热度更高的文章都应出现在 recent，实际 %v", recentIDs)
	}

	curated := list(home, "curated")
	// 后端不再排除 recent：curated 按热度取满 3 篇，与 recent 重叠是允许的。
	want := []uint{overlap.ID, second.ID, third.ID}
	if len(curated) != len(want) {
		t.Fatalf("curated 应取满 3 篇，实际 %d: %v", len(curated), curated)
	}
	for i, id := range want {
		got := uint(number(curated[i].(map[string]any)["id"]))
		if got != id {
			t.Fatalf("curated 第 %d 位应为 %d（按热度倒序），实际 %d", i, id, got)
		}
		if !recentIDs[id] {
			t.Fatalf("第 %d 位 %d 应在 recent 里，用于证明后端允许重叠", i, id)
		}
	}
	for _, item := range curated {
		if uint(number(item.(map[string]any)["id"])) == featured.ID {
			t.Fatalf("置顶文章已在 hero，不应重复出现在 curated")
		}
	}
}

// TestHomeSSRShellIdentity 门面改版：首页不再直出任何作者文本（身份行/简介已下线），
// 只保留由 owner.github 驱动的 GitHub 导流按钮；URL 必须转义。
func TestHomeSSRShellIdentity(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "shellidentity")
	engine := homeTestEngine(t, s)
	render := func() string {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/", nil)
		req.Host = "example.com"
		engine.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("首页应返回 200，实际 %d", rec.Code)
		}
		return rec.Body.String()
	}

	if page := render(); strings.Contains(page, "hero-identity") {
		t.Fatalf("门面不应再渲染身份行: %s", page)
	}

	status, updated := s.do(t, "PUT", "/api/admin/settings", token, map[string]any{
		"siteName": "测试站", "siteOwner": "维嘉",
		"ownerBio":    "独立开发者 · 做自托管的小工具。",
		"ownerGithub": "https://github.com/qweijiaq",
	})
	if status != http.StatusOK {
		t.Fatalf("保存站主身份失败: %d %v", status, updated)
	}

	page := render()
	// 只看注入的壳 HTML：boot JSON 携带 owner.bio 是给站内组件用的，不算门面渲染。
	shellHTML := page
	if i := strings.Index(page, `id="folio-boot"`); i >= 0 {
		shellHTML = page[:i]
	}
	if strings.Contains(shellHTML, "独立开发者") || strings.Contains(shellHTML, "做自托管的小工具") {
		t.Fatalf("bio 不应出现在门面: %s", shellHTML)
	}
	if !strings.Contains(page, `href="https://github.com/qweijiaq"`) {
		t.Fatalf("配置 github 后应直出 GitHub 导流按钮: %s", page)
	}
	for _, want := range []string{`href="/articles"`, `href="/docs"`, `class="frontpage-empty"`} {
		if !strings.Contains(page, want) {
			t.Fatalf("门面应直出 %s: %s", want, page)
		}
	}

	// GitHub URL 里的引号/标记必须被转义，不能逃逸成属性或脚本。
	status, updated = s.do(t, "PUT", "/api/admin/settings", token, map[string]any{
		"siteName": "测试站", "siteOwner": "维嘉",
		"ownerGithub": `https://example.com/"><img src=x onerror=alert(1)>`,
	})
	if status != http.StatusOK {
		t.Fatalf("保存身份文本失败: %d %v", status, updated)
	}
	if page := render(); strings.Contains(page, "<img src=x") {
		t.Fatalf("GitHub 链接必须被转义: %s", page)
	}
}

func TestOwnerIdentityValidation(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "identityguard")

	status, updated := s.do(t, "PUT", "/api/admin/settings", ownerToken, map[string]any{
		"siteName":     "测试站",
		"siteOwner":    "tester",
		"ownerGithub":  "javascript:alert(1)",
		"ownerTwitter": " ftp://example.com/x ",
	})
	if status != http.StatusOK {
		t.Fatalf("危险协议应被清空而不是拒绝: %d %v", status, updated)
	}
	status, siteData := s.do(t, "GET", "/api/site", "", nil)
	owner := obj(obj(siteData, "site"), "owner")
	if status != http.StatusOK || owner["github"] != "" || owner["twitter"] != nil {
		t.Fatalf("非 http(s) 链接应存空串: %v", owner)
	}

	longLink := "https://github.com/" + strings.Repeat("a", 300)
	status, _ = s.do(t, "PUT", "/api/admin/settings", ownerToken, map[string]any{
		"siteName": "测试站", "siteOwner": "tester", "ownerGithub": longLink,
	})
	if status != http.StatusBadRequest {
		t.Fatalf("超长 GitHub 链接应返回 400，实际 %d", status)
	}
	// 上限内的长链接仍然要能保存，别把校验写成"长一点就拒"。
	limitLink := "https://github.com/" + strings.Repeat("a", 200-len("https://github.com/"))
	if len(limitLink) != 200 {
		t.Fatalf("构造的边界链接长度应为 200，实际 %d", len(limitLink))
	}
	status, updated = s.do(t, "PUT", "/api/admin/settings", ownerToken, map[string]any{
		"siteName": "测试站", "siteOwner": "tester", "ownerGithub": limitLink,
	})
	if status != http.StatusOK {
		t.Fatalf("200 字符的 GitHub 链接应可保存: %d %v", status, updated)
	}
}

// 探活接口 /api/session：未登录返回 200 + user:null（不让公开站每个访客
// 首屏都在控制台留一条 401），登录后返回与 /me 相同的用户结构。
func TestSessionProbeNever401(t *testing.T) {
	s := newTestAPI(t)
	status, data := s.do(t, "GET", "/api/session", "", nil)
	if status != http.StatusOK {
		t.Fatalf("未登录探活应 200，实际 %d", status)
	}
	if data["user"] != nil {
		t.Fatalf("未登录探活 user 应为 null，实际 %v", data["user"])
	}

	token, _ := s.register(t, "sessionprobe")
	status, data = s.do(t, "GET", "/api/session", token, nil)
	if status != http.StatusOK {
		t.Fatalf("已登录探活应 200，实际 %d", status)
	}
	user, _ := data["user"].(map[string]any)
	if user == nil || user["username"] != "sessionprobe" {
		t.Fatalf("已登录探活应返回用户信息，实际 %v", data)
	}
}

func TestRetiredWritingAndProfileFeatures(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "oldprofile")
	for method, paths := range map[string][]string{"PUT": {"/api/me/featured-doc"}, "POST": {"/api/admin/publish/review", "/api/admin/markdown/format"}} {
		for _, path := range paths {
			if code, _, _ := s.raw(t, method, path, token); code != 404 {
				t.Fatalf("%s: %d", path, code)
			}
		}
	}
	code, profile := s.do(t, "GET", "/api/users/oldprofile", token, nil)
	if code != 200 || profile["identity"] != nil || profile["topDoc"] != nil {
		t.Fatalf("profile %d %v", code, profile)
	}
}

func TestContentManagementFiltersAndScope(t *testing.T) {
	s := newTestAPI(t)
	owner, _ := s.register(t, "scopeowner")
	staff := s.promoteAdmin(t, owner, "scopestaff")
	reader, _ := s.register(t, "scopereader")
	code, data := s.do(t, "POST", "/api/categories", owner, map[string]any{"name": "范围"})
	if code != 201 {
		t.Fatal(data)
	}
	category := uint(number(obj(data, "category")["id"]))
	for i, token := range []string{owner, staff, owner} {
		payload := map[string]any{"kind": "doc", "title": []string{"shared one", "shared two", "unrelated"}[i], "content": "shared", "status": "draft", "categoryID": category, "pinned": true}
		code, res := s.do(t, "POST", "/api/docs", token, payload)
		if code != 201 || obj(res, "doc")["pinned"] == true {
			t.Fatalf("create %d: %v", code, res)
		}
	}
	for _, tc := range []struct {
		token, suffix string
		want          int
	}{
		{owner, "", 2}, {owner, "&mine=1", 1}, {staff, "&mine=0", 1}, {owner, "&categoryID=" + itoa(category+1), 0},
	} {
		code, res := s.do(t, "GET", "/api/admin/docs?kind=doc&q=shared&status=draft"+tc.suffix, tc.token, nil)
		if code != 200 || len(list(res, "items")) != tc.want {
			t.Fatalf("want %d, got %d %v", tc.want, code, res)
		}
	}
	for _, path := range []string{"/api/admin/docs", "/api/admin/system"} {
		if code, _, _ := s.raw(t, "GET", path, reader); code != 403 {
			t.Fatalf("%s: %d", path, code)
		}
	}
}

// 已命中的首屏缓存也必须在父文档转私密时立即失效，包括引导 JSON。
func TestFrontpageRespectsInheritedPrivacy(t *testing.T) {
	s := newTestAPI(t)
	owner, _ := s.register(t, "frontpageowner")
	engine := homeTestEngine(t, s)
	render := func() string {
		t.Helper()
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
		if rec.Code != 200 {
			t.Fatal(rec.Code)
		}
		return rec.Body.String()
	}
	create := func(title string, parent uint) uint {
		t.Helper()
		body := map[string]any{"kind": "doc", "title": title, "content": "文档正文", "status": "published"}
		if parent != 0 {
			body["parentID"] = parent
		}
		status, data := s.do(t, "POST", "/api/docs", owner, body)
		if status != 201 {
			t.Fatal(status, data)
		}
		return uint(number(obj(data, "doc")["id"]))
	}
	id := create("目录样本", 0)
	create("子项样本", id)
	if !strings.Contains(render(), "子项样本") {
		t.Fatal("缺少公开子项")
	}
	status, data := s.do(t, "PUT", "/api/docs/"+itoa(id), owner, map[string]any{"kind": "doc", "title": "目录样本", "content": "文档正文", "status": "published", "private": true})
	if status != 200 {
		t.Fatal(status, data)
	}
	if strings.Contains(render(), "样本") {
		t.Fatal("私密目录及其子项不应出现在首屏")
	}
}
