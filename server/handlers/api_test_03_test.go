package handlers_test

import (
	"encoding/json"
	"fmt"
	"folio/server/config"
	"folio/server/models"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestUserPrivacySettings(t *testing.T) {
	s := newTestAPI(t)
	aliceToken, _ := s.register(t, "alice")
	bobToken, _ := s.register(t, "bob")

	status, settings := s.do(t, "GET", "/api/me/settings", aliceToken, nil)
	initial := obj(settings, "settings")
	if status != http.StatusOK || initial["openPrivateChat"] != true ||
		initial["openFollowMessage"] != nil || initial["openAccessMessage"] != nil {
		t.Fatalf("默认隐私设置不正确: %d %v", status, settings)
	}

	status, created := s.do(t, "POST", "/api/docs", aliceToken, map[string]any{
		"kind": "article", "title": "隐私测试文章", "content": "正文", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建文章失败: %d %v", status, created)
	}
	docID := uint(number(obj(created, "doc")["id"]))

	status, notificationData := s.do(t, "GET", "/api/notifications", aliceToken, nil)
	if status != http.StatusOK {
		t.Fatalf("读取通知失败: %d", status)
	}
	before := len(list(notificationData, "items"))

	status, _ = s.do(t, "PUT", "/api/me/settings", aliceToken, map[string]any{
		"openFollow": false, "openFans": false, "openPrivateChat": false,
		"openCommentMessage": false, "openDiggMessage": false, "homeStyle": "plain",
	})
	if status != http.StatusOK {
		t.Fatalf("保存隐私设置失败: %d", status)
	}

	status, profileData := s.do(t, "GET", "/api/users/alice", bobToken, nil)
	profileSettings := obj(profileData, "settings")
	if status != http.StatusOK || profileSettings["openFans"] != nil || profileSettings["homeStyle"] != nil || profileSettings["openPrivateChat"] != false {
		t.Fatalf("公开主页没有反映隐私设置: %d %v", status, profileData)
	}
	status, _ = s.do(t, "POST", "/api/docs/"+itoa(docID)+"/like", bobToken, nil)
	if status != http.StatusOK {
		t.Fatalf("点赞失败: %d", status)
	}
	status, comment := s.do(t, "POST", "/api/docs/"+itoa(docID)+"/comments", bobToken, map[string]string{"content": "关闭通知后的评论"})
	if status != http.StatusCreated {
		t.Fatalf("评论失败: %d %v", status, comment)
	}
	_, notificationData = s.do(t, "GET", "/api/notifications", aliceToken, nil)
	if after := len(list(notificationData, "items")); after != before {
		t.Fatalf("关闭通知后不应新增通知: before=%d after=%d", before, after)
	}

	status, _ = s.do(t, "POST", "/api/messages/with/alice", bobToken, map[string]string{"content": "你好"})
	if status != http.StatusForbidden {
		t.Fatalf("关闭私信后应返回 403，实际 %d", status)
	}

	status, _ = s.do(t, "PUT", "/api/me/settings", aliceToken, map[string]any{
		"openFollow": true, "openFans": true, "openPrivateChat": true,
		"openCommentMessage": true, "openDiggMessage": true, "homeStyle": "compact",
	})
	if status != http.StatusOK {
		t.Fatalf("重新打开隐私设置失败: %d", status)
	}
	status, _ = s.do(t, "POST", "/api/messages/with/alice", bobToken, map[string]string{"content": "现在可以了"})
	if status != http.StatusCreated {
		t.Fatalf("打开私信后应可发送，实际 %d", status)
	}
}

func TestMyLoginRecords(t *testing.T) {
	s := newTestAPI(t)
	token, userID := s.register(t, "loginlog")
	status, loginData := s.do(t, "POST", "/api/auth/login", "", map[string]string{
		"username": "loginlog", "password": "password123",
	})
	if status != http.StatusOK {
		t.Fatalf("登录失败: %d %v", status, loginData)
	}
	loginToken, _ := loginData["token"].(string)

	status, records := s.do(t, "GET", "/api/me/login-records", loginToken, nil)
	if status != http.StatusOK {
		t.Fatalf("读取登录记录失败: %d", status)
	}
	actions := map[string]bool{}
	for _, item := range list(records, "items") {
		entry := item.(map[string]any)
		if uint(number(entry["userID"])) != userID {
			t.Fatalf("登录记录不应包含其他用户: %v", entry)
		}
		actions[fmt.Sprint(entry["action"])] = true
	}
	if !actions["登录"] || !actions["注册账号"] {
		t.Fatalf("登录记录缺少关键动作: %v", actions)
	}
	_ = token
}

func TestQQLogin(t *testing.T) {
	qqServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/oauth2.0/token":
			_, _ = w.Write([]byte(`{"access_token":"fake-token","expires_in":3600}`))
		case "/oauth2.0/me":
			_, _ = w.Write([]byte(`{"client_id":"test-app","openid":"openid-123"}`))
		case "/user/get_user_info":
			_, _ = w.Write([]byte(`{"ret":0,"nickname":"QQ 小友"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer qqServer.Close()

	s := newTestAPI(t, func(cfg *config.Config) {
		cfg.QQAppID = "test-app"
		cfg.QQAppKey = "test-key"
		cfg.QQRedirect = "http://localhost:8080/api/auth/qq/callback"
		cfg.QQAPIBase = qqServer.URL
	})
	s.register(t, "qqbase")

	status, data := s.do(t, "GET", "/api/auth/qq/status", "", nil)
	if status != http.StatusOK || data["enabled"] != true {
		t.Fatalf("QQ 登录应启用: %d %v", status, data)
	}
	status, data = s.do(t, "GET", "/api/auth/qq/url", "", nil)
	if status != http.StatusOK {
		t.Fatalf("获取 QQ 登录地址失败: %d %v", status, data)
	}
	authURL, _ := data["url"].(string)
	parsed, err := url.Parse(authURL)
	if err != nil || parsed.Query().Get("client_id") != "test-app" || parsed.Query().Get("state") == "" {
		t.Fatalf("QQ 授权地址不正确: %s", authURL)
	}
	state := parsed.Query().Get("state")

	callbackPath := "/api/auth/qq/callback?code=fake-code&state=" + url.QueryEscape(state)
	req := httptest.NewRequest("GET", callbackPath, nil)
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("QQ 回调应重定向，实际 %d: %s", rec.Code, rec.Body.String())
	}
	location, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatalf("解析回调地址失败: %v", err)
	}
	ticket := location.Query().Get("qq_ticket")
	if ticket == "" {
		t.Fatalf("回调没有返回登录凭证: %s", location.String())
	}

	status, exchanged := s.do(t, "POST", "/api/auth/qq/exchange", "", map[string]string{"ticket": ticket})
	if status != http.StatusOK {
		t.Fatalf("兑换 QQ 登录凭证失败: %d %v", status, exchanged)
	}
	user := obj(exchanged, "user")
	if !strings.HasPrefix(fmt.Sprint(user["username"]), "qq_") || user["nickname"] != "QQ 小友" {
		t.Fatalf("QQ 用户信息不正确: %v", user)
	}

	// 同一个 openid 再次登录应复用账号
	req = httptest.NewRequest("GET", callbackPath, nil)
	rec = httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	location, _ = url.Parse(rec.Header().Get("Location"))
	ticket = location.Query().Get("qq_ticket")
	status, exchangedAgain := s.do(t, "POST", "/api/auth/qq/exchange", "", map[string]string{"ticket": ticket})
	if status != http.StatusOK || obj(exchangedAgain, "user")["id"] != user["id"] {
		t.Fatalf("QQ 重复登录应复用账号: %d %v", status, exchangedAgain)
	}

	status, _ = s.do(t, "GET", "/api/me", exchangedAgain["token"].(string), nil)
	if status != http.StatusOK {
		t.Fatalf("QQ 登录 token 不可用: %d", status)
	}

	// 非法 state 应被拒绝
	req = httptest.NewRequest("GET", "/api/auth/qq/callback?code=fake&state=bad", nil)
	rec = httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	badLocation, _ := url.Parse(rec.Header().Get("Location"))
	if badLocation == nil || badLocation.Query().Get("qq_error") == "" {
		t.Fatalf("非法 state 应返回错误: %s", rec.Header().Get("Location"))
	}
}

func TestQQDisabledByDefault(t *testing.T) {
	s := newTestAPI(t)
	status, data := s.do(t, "GET", "/api/auth/qq/status", "", nil)
	if status != http.StatusOK || data["enabled"] != false {
		t.Fatalf("默认应关闭 QQ 登录: %d %v", status, data)
	}
	status, _ = s.do(t, "GET", "/api/auth/qq/url", "", nil)
	if status != http.StatusServiceUnavailable {
		t.Fatalf("未配置时获取 QQ 地址应返回 503，实际 %d", status)
	}
}

func TestCaptchaDebugMode(t *testing.T) {
	s := newTestAPI(t, func(cfg *config.Config) {
		cfg.LoginCaptcha = true
		cfg.CaptchaDebug = true
	})
	// 调试答案只在回环地址上返回，这里模拟本机访问。
	req := httptest.NewRequest("GET", "/api/auth/captcha", nil)
	req.RemoteAddr = "127.0.0.1:23456"
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	status := rec.Code
	data := map[string]any{}
	if err := json.Unmarshal(rec.Body.Bytes(), &data); err != nil {
		t.Fatalf("解析调试验证码响应失败: %v", err)
	}
	if status != http.StatusOK {
		t.Fatalf("读取调试验证码失败: %d", status)
	}
	id, _ := data["captchaId"].(string)
	code, _ := data["debugCode"].(string)
	if id == "" || code == "" {
		t.Fatalf("调试模式应返回验证码答案: %v", data)
	}
	status, _ = s.do(t, "POST", "/api/auth/login", "", map[string]string{
		"username": "nobody", "password": "password123", "captchaId": id, "captchaCode": code,
	})
	if status != http.StatusUnauthorized {
		t.Fatalf("调试答案应能通过图形验证码，实际 %d", status)
	}
}

func TestSEOEndpoints(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "seoowner")

	status, created := s.do(t, "POST", "/api/docs", token, map[string]any{
		"kind": "article", "title": "分享卡片测试文章", "abstract": "这是摘要，用于 RSS 与分享卡片。",
		"content": "正文内容", "tags": []string{"SEO", "测试"}, "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建文章失败: %d %v", status, created)
	}
	articleID := uint(number(obj(created, "doc")["id"]))
	status, docCreated := s.do(t, "POST", "/api/docs", token, map[string]any{
		"kind": "doc", "title": "分享卡片测试文档", "content": "文档正文", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建文档失败: %d %v", status, docCreated)
	}
	docID := uint(number(obj(docCreated, "doc")["id"]))
	status, _ = s.do(t, "POST", "/api/docs", token, map[string]any{
		"kind": "article", "title": "不应出现在订阅里的草稿", "content": "草稿", "status": "draft",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建草稿失败: %d", status)
	}

	status, headers, feed := s.raw(t, "GET", "/feed.xml", "")
	if status != http.StatusOK || !strings.Contains(headers.Get("Content-Type"), "rss+xml") {
		t.Fatalf("RSS 响应异常: %d %s", status, headers.Get("Content-Type"))
	}
	if !strings.Contains(feed, "分享卡片测试文章") || !strings.Contains(feed, fmt.Sprintf("/articles/%d", articleID)) {
		t.Fatalf("RSS 缺少文章: %s", feed)
	}
	if strings.Contains(feed, "不应出现在订阅里的草稿") {
		t.Fatalf("RSS 不应包含草稿: %s", feed)
	}

	status, _, sitemap := s.raw(t, "GET", "/sitemap.xml", "")
	if status != http.StatusOK {
		t.Fatalf("sitemap 状态异常: %d", status)
	}
	for _, want := range []string{"/articles", "/docs", fmt.Sprintf("/articles/%d", articleID), fmt.Sprintf("/docs/%d", docID), "/u/seoowner"} {
		if !strings.Contains(sitemap, want) {
			t.Fatalf("sitemap 缺少 %s", want)
		}
	}
	if strings.Contains(sitemap, "不应出现在订阅里的草稿") {
		t.Fatalf("sitemap 不应包含草稿")
	}

	status, _, robots := s.raw(t, "GET", "/robots.txt", "")
	if status != http.StatusOK || !strings.Contains(robots, "Sitemap: http://example.com/sitemap.xml") || !strings.Contains(robots, "Disallow: /admin") {
		t.Fatalf("robots.txt 异常: %d %s", status, robots)
	}
	// robots 的 Disallow 是前缀匹配：裸写 "/me" 会连 sitemap 里的 /media 与
	// /media/:type 一起挡掉，必须用 "$" 锚定到 /me 本身。
	if strings.Contains(robots, "Disallow: /me\n") || !strings.Contains(robots, "Disallow: /me$") {
		t.Fatalf("robots.txt 的 /me 未精确锚定，会误伤 /media: %s", robots)
	}
	if !strings.Contains(robots, "Allow: /") {
		t.Fatalf("robots.txt 缺少 Allow: /: %s", robots)
	}

	status, headers, image := s.raw(t, "GET", "/api/art/cover.png?seed=1&kind=article", "")
	if status != http.StatusOK || headers.Get("Content-Type") != "image/png" || !strings.HasPrefix(image, "\x89PNG") {
		t.Fatalf("分享图异常: %d %s", status, headers.Get("Content-Type"))
	}

	dist := t.TempDir()
	index := `<!doctype html><html><head><!--folio:meta--><title>旧标题</title></head><body></body></html>`
	if err := os.WriteFile(filepath.Join(dist, "index.html"), []byte(index), 0o644); err != nil {
		t.Fatalf("写入测试 index.html 失败: %v", err)
	}
	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	req := httptest.NewRequest("GET", fmt.Sprintf("/articles/%d", articleID), nil)
	req.Host = "example.com"
	ctx.Request = req
	s.api.ServeIndex(ctx, dist)
	page := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(page, "分享卡片测试文章 · 测试站") {
		t.Fatalf("服务端标题注入异常: %d %s", rec.Code, page)
	}
	if !strings.Contains(page, `property="og:image"`) || !strings.Contains(page, "application/ld+json") {
		t.Fatalf("分享元信息不完整: %s", page)
	}

	rec = httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest("GET", "/projects", nil)
	ctx.Request.Host = "example.com"
	s.api.ServeIndex(ctx, dist)
	projectsPage := rec.Body.String()
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/#projects" {
		t.Fatalf("项目页元信息不完整: %d %s", rec.Code, projectsPage)
	}
}

// seoTestEngine 用临时 dist 驱动 ServeIndex，并放开任意路径，便于断言各页面的 head。
func seoTestEngine(t *testing.T, s *testAPI) *gin.Engine {
	t.Helper()
	dist := t.TempDir()
	index := `<!doctype html><html><head><!--folio:meta--><title>旧标题</title></head><body></body></html>`
	if err := os.WriteFile(filepath.Join(dist, "index.html"), []byte(index), 0o644); err != nil {
		t.Fatalf("写入测试 index.html 失败: %v", err)
	}
	engine := gin.New()
	engine.NoRoute(func(c *gin.Context) { s.api.ServeIndex(c, dist) })
	return engine
}

// TestSEOMetaForNewRoutes 验证项目/时间线/合集页的分享元信息已补齐：
// og:title 带中文标题、og:image 指向站内封面、og:image:alt 与 twitter 卡片齐全。
func TestSEOMetaForNewRoutes(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "seoroutesowner")

	for _, project := range []string{"纸面手账", "线稿生成器", "笔记同步"} {
		status, data := s.do(t, "POST", "/api/admin/projects", token, map[string]any{
			"title": project, "summary": project + "的简介。", "url": "https://example.org/" + project, "visible": true,
		})
		if status != http.StatusCreated {
			t.Fatalf("创建项目失败: %d %v", status, data)
		}
	}
	status, created := s.do(t, "POST", "/api/series", token, map[string]string{
		"title": "手绘风格校准", "description": "从纸面到线稿，一路把视觉语言校准到位。",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建合集失败: %d %v", status, created)
	}
	seriesID := uint(number(obj(created, "series")["id"]))

	engine := seoTestEngine(t, s)
	fetch := func(path string) string {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", path, nil)
		req.Host = "example.com"
		engine.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s 应返回 200，实际 %d", path, rec.Code)
		}
		return rec.Body.String()
	}

	cases := []struct {
		path        string
		title       string
		imageSeed   string
		description string
	}{
		// 摘要采样走 projectOrder（featured DESC, sort ASC, created_at DESC, id DESC），
		// 三条项目均为 sort=0，所以顺序是 id 倒序——与项目墙首屏同一条口径。
		{path: "/series", title: "合集", imageSeed: "series", description: "按系列读的文章合集：手绘风格校准"},
		{path: fmt.Sprintf("/series/%d", seriesID), title: "手绘风格校准", imageSeed: fmt.Sprintf("series-%d", seriesID), description: "从纸面到线稿，一路把视觉语言校准到位。"},
	}
	for _, tc := range cases {
		page := fetch(tc.path)
		if want := fmt.Sprintf(`property="og:title" content="%s · 测试站"`, tc.title); !strings.Contains(page, want) {
			t.Fatalf("%s 的 og:title 应含 %q: %s", tc.path, tc.title, page)
		}
		if !strings.Contains(page, `property="og:image:alt" content="`+tc.title) {
			t.Fatalf("%s 应带非空 og:image:alt: %s", tc.path, page)
		}
		if want := fmt.Sprintf("cover.png?seed=%s&amp;kind=site", tc.imageSeed); !strings.Contains(page, want) {
			t.Fatalf("%s 的 og:image 应使用 %s: %s", tc.path, want, page)
		}
		if want := `property="og:description" content="` + tc.description; !strings.Contains(page, want) {
			t.Fatalf("%s 的 og:description 应含 %q: %s", tc.path, tc.description, page)
		}
		if !strings.Contains(page, `name="twitter:card" content="summary_large_image"`) ||
			!strings.Contains(page, `name="twitter:title" content="`+tc.title) ||
			!strings.Contains(page, `name="twitter:description" content="`+tc.description) {
			t.Fatalf("%s 的 twitter 卡片不完整: %s", tc.path, page)
		}
	}

	// 文章详情的分享图仍按文档 ID 生成，换成标题 seed 会让老卡片全部换图。
	status, docCreated := s.do(t, "POST", "/api/docs", token, map[string]any{
		"kind": "article", "title": "分享图种子文章", "abstract": "摘要", "content": "正文", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建文章失败: %d %v", status, docCreated)
	}
	articleID := uint(number(obj(docCreated, "doc")["id"]))
	articlePage := fetch(fmt.Sprintf("/articles/%d", articleID))
	if want := fmt.Sprintf("cover.png?seed=doc-%d&amp;kind=article", articleID); !strings.Contains(articlePage, want) {
		t.Fatalf("文章分享图应用 doc-<id> 种子 %s: %s", want, articlePage)
	}

	// 查库失败（合集不存在）时回落默认标题，且整页状态码是 404 而不是 200 空壳。
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", fmt.Sprintf("/series/%d", seriesID+9999), nil)
	req.Host = "example.com"
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("缺失合集应 404，实际 %d", rec.Code)
	}
	missingPage := rec.Body.String()
	if !strings.Contains(missingPage, `property="og:title" content="合集 · 测试站"`) {
		t.Fatalf("缺失合集应回落默认标题: %s", missingPage)
	}
	if strings.Contains(missingPage, `rel="canonical"`) {
		t.Fatalf("缺失合集不应带 canonical: %s", missingPage)
	}
}

// TestSitemapIncludesSeriesAndProjects 验证 sitemap 收录合集列表与每个合集页。
func TestSitemapIncludesSeriesAndProjects(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "sitemapowner")
	status, created := s.do(t, "POST", "/api/series", token, map[string]string{
		"title": "sitemap 合集", "description": "用于 sitemap 的合集。",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建合集失败: %d %v", status, created)
	}
	seriesID := uint(number(obj(created, "series")["id"]))

	status, _, sitemap := s.raw(t, "GET", "/sitemap.xml", "")
	if status != http.StatusOK {
		t.Fatalf("sitemap 状态异常: %d", status)
	}
	for _, want := range []string{
		"http://example.com/series<",
		fmt.Sprintf("http://example.com/series/%d<", seriesID),
	} {
		if !strings.Contains(sitemap, want) {
			t.Fatalf("sitemap 缺少 %s", want)
		}
	}
}

func TestSitemapExcludesRetiredPages(t *testing.T) {
	s := newTestAPI(t)
	status, _, sitemap := s.raw(t, "GET", "/sitemap.xml", "")
	if status != http.StatusOK {
		t.Fatalf("sitemap 状态异常: %d", status)
	}
	for _, path := range []string{
		"/media", "/reading", "/shouts", "/questions",
		"/collections", "/trajectory", "/watch", "/links", "/changelog", "/reports",
	} {
		want := "http://example.com" + path + "<"
		if strings.Contains(sitemap, want) {
			t.Fatalf("sitemap 不应包含 %s", want)
		}
	}
}

func TestAdminDashboard(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "dashboardowner")
	readerToken, _ := s.register(t, "dashboardreader")
	status, created := s.do(t, "POST", "/api/docs", ownerToken, map[string]any{
		"kind": "article", "title": "看板测试文章", "content": "正文", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建看板测试文章失败: %d %v", status, created)
	}
	docID := uint(number(obj(created, "doc")["id"]))
	status, _ = s.do(t, "GET", "/api/docs/"+itoa(docID), readerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("读取文章失败: %d", status)
	}

	status, dashboard := s.do(t, "GET", "/api/admin/dashboard?range=7", ownerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("读取数据看板失败: %d %v", status, dashboard)
	}
	trend := obj(dashboard, "trend")
	dates := list(trend, "dates")
	if len(dates) != 7 || len(list(trend, "views")) != 7 {
		t.Fatalf("7 天趋势长度不正确: %v", trend)
	}
	if number(obj(dashboard, "summary")["views"]) < 1 {
		t.Fatalf("阅读总量应至少为 1: %v", dashboard)
	}
	top := list(dashboard, "top")
	if len(top) == 0 || top[0].(map[string]any)["id"] != float64(docID) {
		t.Fatalf("热门内容不正确: %v", top)
	}
	if dashboard["activity"] != nil || trend["logins"] != nil || obj(dashboard, "summary")["todayLogins"] != nil {
		t.Fatal("看板仍返回登录或活动数据")
	}
	status, dashboard = s.do(t, "GET", "/api/admin/system", ownerToken, nil)
	if status != 200 || number(obj(dashboard, "system")["goroutines"]) <= 0 {
		t.Fatalf("系统信息不正确: %v", dashboard["system"])
	}

	var daily int64
	s.api.DB.Model(&models.DocDailyStat{}).Where("doc_id = ?", docID).Count(&daily)
	if daily != 1 {
		t.Fatalf("应写入一条每日阅读统计，实际 %d", daily)
	}

	status, dashboard = s.do(t, "GET", "/api/admin/dashboard?range=30", ownerToken, nil)
	if status != http.StatusOK || len(list(obj(dashboard, "trend"), "dates")) != 30 {
		t.Fatalf("30 天看板异常: %d %v", status, dashboard)
	}
	status, _ = s.do(t, "GET", "/api/admin/dashboard", readerToken, nil)
	if status != http.StatusForbidden {
		t.Fatalf("读者不应能查看看板，实际 %d", status)
	}

	status, _ = s.do(t, "DELETE", "/api/docs/"+itoa(docID), ownerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("删除看板测试文章失败: %d", status)
	}
	s.api.DB.Model(&models.DocDailyStat{}).Where("doc_id = ?", docID).Count(&daily)
	if daily != 0 {
		t.Fatalf("删除内容后每日统计应一并清理，实际 %d", daily)
	}
}

func TestInviteRegisterWithEmail(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "emailinviteowner")
	// 先创建超管，再启用调试邮件，避免“启用邮件后注册必须填验证码”影响测试准备。
	s.api.Cfg.MailDebug = true
	s.api.Mail = &recordingMailer{messages: make(chan mailMessage, 10)}

	status, _ := s.do(t, "PUT", "/api/admin/settings", ownerToken, map[string]any{
		"siteName": "测试站", "siteDesc": "测试", "siteOwner": "tester",
		"allowRegister": false, "loginCaptcha": false,
	})
	if status != http.StatusOK {
		t.Fatalf("关闭注册失败: %d", status)
	}

	status, inviteData := s.do(t, "POST", "/api/admin/invites", ownerToken, map[string]any{
		"note": "邮件邀请", "expiresInDays": 7,
	})
	if status != http.StatusCreated {
		t.Fatalf("创建邀请码失败: %d %v", status, inviteData)
	}
	inviteCode, _ := obj(inviteData, "invite")["code"].(string)
	if inviteCode == "" {
		t.Fatalf("邀请码为空: %v", inviteData)
	}

	email := "invited-by-email@example.com"
	status, sent := s.do(t, "POST", "/api/auth/email/code", "", map[string]string{
		"email": email, "purpose": "register", "invite": inviteCode,
	})
	if status != http.StatusOK {
		t.Fatalf("关闭注册后带邀请码应能发送注册验证码: %d %v", status, sent)
	}
	code, _ := sent["debugCode"].(string)
	if len(code) != 6 {
		t.Fatalf("调试模式应返回验证码: %v", sent)
	}

	status, registered := s.do(t, "POST", "/api/auth/register", "", map[string]string{
		"username": "invitedemail", "nickname": "邮件受邀", "email": email,
		"password": "password123", "code": code, "invite": inviteCode,
	})
	if status != http.StatusCreated {
		t.Fatalf("邀请 + 邮箱验证码注册失败: %d %v", status, registered)
	}
	if registered["token"] == "" {
		t.Fatal("邀请注册后应返回 token")
	}

	// 没有邀请码时仍然应拒绝注册验证码，避免公开注册被绕过。
	status, _ = s.do(t, "POST", "/api/auth/email/code", "", map[string]string{
		"email": "no-invite@example.com", "purpose": "register",
	})
	if status != http.StatusForbidden {
		t.Fatalf("关闭注册且无邀请码时应拒绝发送验证码, 实际 %d", status)
	}
}
