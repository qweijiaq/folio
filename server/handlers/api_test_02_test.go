package handlers_test

import (
	"encoding/base64"
	"fmt"
	"folio/server/config"
	"folio/server/models"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestLegacyFavorites(t *testing.T) {
	s := newTestAPI(t)
	token, uid := s.register(t, "folderuser")
	status, doc := s.do(t, "POST", "/api/docs", token, map[string]any{
		"kind": "article", "title": "收藏夹测试", "content": "x", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建文章失败: %d", status)
	}
	docID := uint(number(obj(doc, "doc")["id"]))
	folder := models.FavoriteFolder{UserID: uid, Name: "待读"}
	legacyRow(t, s, &folder)
	legacyRow(t, s, &models.Favorite{UserID: uid, DocID: docID, FolderID: folder.ID})
	if code, _, _ := s.raw(t, "GET", "/api/favorite-folders", token); code != 404 {
		t.Fatalf("folders: %d", code)
	}
	status, data := s.do(t, "GET", "/api/me/favorites?folderID=999", token, nil)
	if status != 200 || !containsDoc(list(data, "items"), docID) {
		t.Fatalf("legacy favorites: %d %v", status, data)
	}
}

func TestCategories(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "catowner")
	readerToken, _ := s.register(t, "catreader")

	status, _ := s.do(t, "POST", "/api/categories", readerToken, map[string]any{"name": "读者分类"})
	if status != http.StatusForbidden {
		t.Fatalf("读者不应能创建分类，实际 %d", status)
	}
	status, created := s.do(t, "POST", "/api/categories", ownerToken, map[string]any{"name": "工程", "sort": 1})
	if status != http.StatusCreated {
		t.Fatalf("创建分类失败: %d %v", status, created)
	}
	categoryID := uint(number(obj(created, "category")["id"]))
	status, _ = s.do(t, "POST", "/api/categories", ownerToken, map[string]any{"name": "工程"})
	if status != http.StatusBadRequest {
		t.Fatalf("重复分类应返回 400，实际 %d", status)
	}

	status, article := s.do(t, "POST", "/api/docs", ownerToken, map[string]any{
		"kind": "article", "title": "带分类的文章", "content": "x", "status": "published",
		"tags": []string{"分类测试"}, "categoryID": categoryID,
	})
	if status != http.StatusCreated {
		t.Fatalf("创建带分类文章失败: %d %v", status, article)
	}
	docID := uint(number(obj(article, "doc")["id"]))
	status, detail := s.do(t, "GET", "/api/docs/"+itoa(docID), "", nil)
	if status != http.StatusOK || obj(detail, "doc")["category"].(map[string]any)["name"] != "工程" {
		t.Fatalf("文章分类未返回: %d %v", status, detail)
	}
	status, filtered := s.do(t, "GET", "/api/docs?kind=article&categoryID="+itoa(categoryID), "", nil)
	if status != http.StatusOK || len(list(filtered, "items")) != 1 {
		t.Fatalf("分类筛选异常: %d %v", status, filtered)
	}

	status, _ = s.do(t, "DELETE", "/api/categories/"+itoa(categoryID), ownerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("删除分类失败: %d", status)
	}
	status, detail = s.do(t, "GET", "/api/docs/"+itoa(docID), "", nil)
	if status != http.StatusOK || obj(detail, "doc")["categoryID"] != nil {
		t.Fatalf("删除分类后文章应变为未分类: %d %v", status, detail)
	}
}

func TestHistoryAndRelated(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "histowner")
	readerToken, _ := s.register(t, "histreader")

	status, first := s.do(t, "POST", "/api/docs", ownerToken, map[string]any{
		"kind": "doc", "title": "第一篇", "content": "x", "status": "published",
		"tags": []string{"共同标签"},
	})
	if status != http.StatusCreated {
		t.Fatalf("创建文章失败: %d", status)
	}
	firstID := uint(number(obj(first, "doc")["id"]))
	status, second := s.do(t, "POST", "/api/docs", ownerToken, map[string]any{
		"kind": "doc", "title": "第二篇", "content": "x", "status": "published",
		"tags": []string{"共同标签"},
	})
	if status != http.StatusCreated {
		t.Fatalf("创建文章失败: %d", status)
	}
	secondID := uint(number(obj(second, "doc")["id"]))

	s.do(t, "GET", "/api/docs/"+itoa(firstID), readerToken, nil)
	status, history := s.do(t, "GET", "/api/me/history", readerToken, nil)
	items := list(history, "items")
	if status != http.StatusOK || len(items) == 0 {
		t.Fatalf("浏览历史为空: %d %v", status, history)
	}
	status, related := s.do(t, "GET", "/api/docs/"+itoa(firstID)+"/related", "", nil)
	found := false
	for _, item := range list(related, "items") {
		if uint(number(item.(map[string]any)["id"])) == secondID {
			found = true
		}
	}
	if status != http.StatusOK || !found {
		t.Fatalf("相关文章未命中: %d %v", status, related)
	}

	status, _ = s.do(t, "DELETE", "/api/me/history", readerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("清空历史失败: %d", status)
	}
	status, history = s.do(t, "GET", "/api/me/history", readerToken, nil)
	if status != http.StatusOK || len(list(history, "items")) != 0 {
		t.Fatalf("清空后历史不为空: %d %v", status, history)
	}
}

func TestAIAnalysis(t *testing.T) {
	payloadText := `{"title":"测试标题","abstract":"测试摘要","tags":["Go","测试"]}`
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"id":"msg_test","type":"message","role":"assistant","model":"claude-opus-5-5","content":[{"type":"text","text":%s}],"stop_reason":"end_turn","stop_sequence":null,"usage":{"input_tokens":10,"output_tokens":20}}`, strconv.Quote(payloadText))
	}))
	defer fake.Close()

	s := newTestAPI(t, func(cfg *config.Config) {
		cfg.AIAPIKey = "test-key"
		cfg.AIBaseURL = fake.URL
		cfg.AIModel = "claude-opus-5-5"
	})
	ownerToken, _ := s.register(t, "aiowner")
	readerToken, _ := s.register(t, "aireader")

	status, aiStatus := s.do(t, "GET", "/api/ai/status", ownerToken, nil)
	if status != http.StatusOK || aiStatus["enabled"] != true {
		t.Fatalf("AI 状态异常: %d %v", status, aiStatus)
	}
	status, _ = s.do(t, "GET", "/api/ai/status", readerToken, nil)
	if status != http.StatusForbidden {
		t.Fatalf("读者不应能访问 AI 状态，实际 %d", status)
	}
	status, result := s.do(t, "POST", "/api/ai/analyze", ownerToken, map[string]any{
		"title":   "",
		"content": "这是一篇关于 Go 与个人知识库的文章，正文足够长，可以用来测试 AI 摘要接口是否正常工作。",
	})
	if status != http.StatusOK || result["title"] != "测试标题" || len(result["tags"].([]any)) != 2 {
		t.Fatalf("AI 摘要结果异常: %d %v", status, result)
	}
	status, _ = s.do(t, "POST", "/api/ai/analyze", readerToken, map[string]any{
		"content": "这是一篇关于 Go 与个人知识库的文章，正文足够长，可以用来测试 AI 摘要接口是否正常工作。",
	})
	if status != http.StatusForbidden {
		t.Fatalf("读者不应能使用 AI 摘要，实际 %d", status)
	}

	plain := newTestAPI(t)
	plainToken, _ := plain.register(t, "plainowner")
	status, plainStatus := plain.do(t, "GET", "/api/ai/status", plainToken, nil)
	if status != http.StatusOK || plainStatus["enabled"] != false {
		t.Fatalf("未配置时应为 disabled: %d %v", status, plainStatus)
	}
}

func TestHealth(t *testing.T) {
	s := newTestAPI(t)
	status, health := s.do(t, "GET", "/api/health", "", nil)
	if status != http.StatusOK || health["ok"] != true || health["db"] != "sqlite" || health["redis"] != "off" {
		t.Fatalf("健康检查异常: %d %v", status, health)
	}
}

func containsDoc(items []any, id uint) bool {
	for _, item := range items {
		doc, _ := item.(map[string]any)
		if uint(number(doc["id"])) == id {
			return true
		}
	}
	return false
}

func itoa(id uint) string {
	return strconv.FormatUint(uint64(id), 10)
}

func TestEmailFlows(t *testing.T) {
	s := newTestAPI(t, func(cfg *config.Config) {
		cfg.MailDebug = true
		cfg.SiteName = "测试站"
	})

	status, data := s.do(t, "GET", "/api/auth/email/status", "", nil)
	if status != http.StatusOK || data["enabled"] != true {
		t.Fatalf("邮件调试模式应启用邮箱能力: %d %v", status, data)
	}

	send := func(email, purpose string, tokens ...string) string {
		t.Helper()
		token := ""
		if len(tokens) > 0 {
			token = tokens[0]
		}
		status, body := s.do(t, "POST", "/api/auth/email/code", token, map[string]string{
			"email": email, "purpose": purpose,
		})
		if status != http.StatusOK {
			t.Fatalf("发送 %s 验证码失败: %d %v", purpose, status, body)
		}
		code, _ := body["debugCode"].(string)
		if len(code) != 6 {
			t.Fatalf("调试模式应返回 6 位验证码: %v", body)
		}
		return code
	}

	email := "newbie@example.com"
	code := send(email, "register")

	status, _ = s.do(t, "POST", "/api/auth/register", "", map[string]string{
		"username": "newbie", "nickname": "新来的", "email": email, "password": "password123",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("缺少验证码时注册应失败, 实际 %d", status)
	}
	status, _ = s.do(t, "POST", "/api/auth/register", "", map[string]string{
		"username": "newbie", "nickname": "新来的", "email": email, "password": "password123", "code": "000000",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("错误验证码注册应失败, 实际 %d", status)
	}
	status, created := s.do(t, "POST", "/api/auth/register", "", map[string]string{
		"username": "newbie", "nickname": "新来的", "email": email, "password": "password123", "code": code,
	})
	if status != http.StatusCreated {
		t.Fatalf("验证码注册失败: %d %v", status, created)
	}
	token, _ := created["token"].(string)
	if token == "" {
		t.Fatal("注册后应返回 token")
	}
	status, _ = s.do(t, "POST", "/api/auth/register", "", map[string]string{
		"username": "newbie2", "nickname": "新来的", "email": email, "password": "password123", "code": code,
	})
	if status != http.StatusBadRequest {
		t.Fatalf("验证码不能重复使用, 实际 %d", status)
	}

	// 邮箱验证码登录
	loginCode := send(email, "login")
	status, logged := s.do(t, "POST", "/api/auth/email/login", "", map[string]string{"email": email, "code": loginCode})
	if status != http.StatusOK {
		t.Fatalf("邮箱验证码登录失败: %d %v", status, logged)
	}
	if logged["token"] == "" || obj(logged, "user")["username"] != "newbie" {
		t.Fatalf("邮箱登录返回不正确: %v", logged)
	}

	// 绑定新邮箱
	bindEmail := "bound@example.com"
	bindCode := send(bindEmail, "bind", token)
	status, bound := s.do(t, "PUT", "/api/me/email", token, map[string]string{"email": bindEmail, "code": bindCode})
	if status != http.StatusOK {
		t.Fatalf("绑定邮箱失败: %d %v", status, bound)
	}
	if obj(bound, "user")["email"] != bindEmail {
		t.Fatalf("绑定后邮箱不正确: %v", bound)
	}

	// 找回密码
	resetCode := send(bindEmail, "reset")
	status, reset := s.do(t, "POST", "/api/auth/password/reset", "", map[string]string{
		"email": bindEmail, "code": resetCode, "password": "newpassword123",
	})
	if status != http.StatusOK {
		t.Fatalf("重置密码失败: %d %v", status, reset)
	}
	status, _ = s.do(t, "POST", "/api/auth/login", "", map[string]string{
		"username": "newbie", "password": "newpassword123",
	})
	if status != http.StatusOK {
		t.Fatalf("新密码登录失败: %d", status)
	}

	// 同一邮箱 60 秒内不能重复发送
	status, _ = s.do(t, "POST", "/api/auth/email/code", "", map[string]string{
		"email": bindEmail, "purpose": "reset",
	})
	if status != http.StatusTooManyRequests {
		t.Fatalf("重复发送应被限流, 实际 %d", status)
	}
}

func TestEmailDisabled(t *testing.T) {
	s := newTestAPI(t)
	status, data := s.do(t, "GET", "/api/auth/email/status", "", nil)
	if status != http.StatusOK || data["enabled"] != false {
		t.Fatalf("未配置邮件时应关闭邮箱能力: %d %v", status, data)
	}
	status, _ = s.do(t, "POST", "/api/auth/email/code", "", map[string]string{
		"email": "someone@example.com", "purpose": "login",
	})
	if status != http.StatusServiceUnavailable {
		t.Fatalf("未配置邮件时发送验证码应返回 503, 实际 %d", status)
	}
}

func TestCaptchaProtection(t *testing.T) {
	s := newTestAPI(t, func(cfg *config.Config) {
		cfg.LoginCaptcha = true
	})

	status, data := s.do(t, "GET", "/api/auth/captcha", "", nil)
	if status != http.StatusOK || data["enabled"] != true {
		t.Fatalf("图形验证码应启用: %d %v", status, data)
	}
	id, _ := data["captchaId"].(string)
	image, _ := data["image"].(string)
	if id == "" || !strings.HasPrefix(image, "data:image/png;base64,") {
		t.Fatalf("图形验证码返回不完整: %v", data)
	}

	status, _ = s.do(t, "POST", "/api/auth/login", "", map[string]string{
		"username": "nobody", "password": "password123",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("缺少图形验证码应返回 400，实际 %d", status)
	}
	status, _ = s.do(t, "POST", "/api/auth/login", "", map[string]string{
		"username": "nobody", "password": "password123", "captchaId": id, "captchaCode": "zzzz",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("错误图形验证码应返回 400，实际 %d", status)
	}

	status, data = s.do(t, "GET", "/api/auth/captcha", "", nil)
	id, _ = data["captchaId"].(string)
	code := s.api.Captcha.Get(id, false)
	if code == "" {
		t.Fatal("测试存储中应能取到图形验证码答案")
	}
	status, _ = s.do(t, "POST", "/api/auth/login", "", map[string]string{
		"username": "nobody", "password": "password123", "captchaId": id, "captchaCode": code,
	})
	if status != http.StatusUnauthorized {
		t.Fatalf("验证码正确后应继续校验账号并返回 401，实际 %d", status)
	}
}

func TestCaptchaDisabled(t *testing.T) {
	s := newTestAPI(t)
	status, data := s.do(t, "GET", "/api/auth/captcha", "", nil)
	if status != http.StatusOK || data["enabled"] != false {
		t.Fatalf("未开启时图形验证码应关闭: %d %v", status, data)
	}
}

func TestSiteSettingsAndLogs(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "siteowner")
	adminToken, adminID := s.register(t, "plainadmin")
	status, _ := s.do(t, "PUT", "/api/admin/users/"+itoa(adminID)+"/role", ownerToken, map[string]any{"role": "admin"})
	if status != http.StatusOK {
		t.Fatalf("提升管理员失败: %d", status)
	}

	status, siteData := s.do(t, "GET", "/api/site", "", nil)
	if status != http.StatusOK {
		t.Fatalf("读取站点失败: %d", status)
	}
	info := obj(siteData, "site")
	if info["name"] != "测试站" || info["allowRegister"] != true {
		t.Fatalf("默认站点设置不正确: %v", info)
	}

	status, updated := s.do(t, "PUT", "/api/admin/settings", ownerToken, map[string]any{
		"siteName":      "新站点",
		"siteDesc":      "新的描述",
		"siteOwner":     "新维护者",
		"allowRegister": false,
		"loginCaptcha":  true,
		"icpBeian":      "浙ICP备2026000000号-1",
		"policeBeian":   "浙公网安备 33010000000000号",
	})
	if status != http.StatusOK {
		t.Fatalf("保存站点设置失败: %d %v", status, updated)
	}
	status, siteData = s.do(t, "GET", "/api/site", "", nil)
	info = obj(siteData, "site")
	if info["name"] != "新站点" || info["allowRegister"] != false ||
		info["icpBeian"] != "浙ICP备2026000000号-1" || info["policeBeian"] != "浙公网安备 33010000000000号" {
		t.Fatalf("站点设置未生效: %v", info)
	}

	status, _ = s.do(t, "POST", "/api/auth/register", "", map[string]string{
		"username": "closed", "nickname": "关闭注册", "email": "closed@example.com", "password": "password123",
	})
	if status != http.StatusForbidden {
		t.Fatalf("关闭注册后应返回 403，实际 %d", status)
	}

	status, captcha := s.do(t, "GET", "/api/auth/captcha", "", nil)
	if status != http.StatusOK || captcha["enabled"] != true {
		t.Fatalf("后台开启图形验证码后应生效: %d %v", status, captcha)
	}

	status, logData := s.do(t, "GET", "/api/admin/logs", ownerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("读取操作日志失败: %d", status)
	}
	actions := map[string]bool{}
	for _, item := range list(logData, "items") {
		entry, _ := item.(map[string]any)
		actions[fmt.Sprint(entry["action"])] = true
	}
	if !actions["注册账号"] || !actions["更新设置"] {
		t.Fatalf("操作日志缺少关键动作: %v", actions)
	}

	// 管理员不能修改站点设置
	status, _ = s.do(t, "PUT", "/api/admin/settings", adminToken, map[string]any{
		"siteName": "越权", "siteDesc": "", "siteOwner": "", "allowRegister": true, "loginCaptcha": false,
	})
	if status != http.StatusForbidden {
		t.Fatalf("管理员不应能修改站点设置，实际 %d", status)
	}
}

// 后台列表分页：前端 Admin.vue 三个 tab 按 page/pageSize 取数并展示 Pagination，
// 需要断言翻页不重叠、total 正确。
func TestAdminListPagination(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "listpageowner")
	for i := 0; i < 3; i++ {
		status, _ := s.do(t, "POST", "/api/docs", ownerToken, map[string]any{
			"kind": "article", "title": fmt.Sprintf("分页文章 %d", i+1), "content": "正文", "status": "published",
		})
		if status != http.StatusCreated {
			t.Fatalf("创建第 %d 篇失败: %d", i+1, status)
		}
	}

	status, p1 := s.do(t, "GET", "/api/admin/docs?page=1&pageSize=2", ownerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("读取后台内容第 1 页失败: %d", status)
	}
	if total, _ := p1["total"].(float64); int(total) != 3 {
		t.Fatalf("后台内容 total 应为 3: %v", p1)
	}
	items1 := list(p1, "items")
	if len(items1) != 2 {
		t.Fatalf("后台内容第 1 页应有 2 条: %v", items1)
	}
	status, p2 := s.do(t, "GET", "/api/admin/docs?page=2&pageSize=2", ownerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("读取后台内容第 2 页失败: %d", status)
	}
	items2 := list(p2, "items")
	if len(items2) != 1 {
		t.Fatalf("后台内容第 2 页应有 1 条: %v", items2)
	}
	seen := map[string]bool{}
	for _, item := range items1 {
		row, _ := item.(map[string]any)
		seen[fmt.Sprint(row["id"])] = true
	}
	for _, item := range items2 {
		row, _ := item.(map[string]any)
		if seen[fmt.Sprint(row["id"])] {
			t.Fatalf("后台内容第 2 页与第 1 页重复: %v", row["id"])
		}
	}

	for _, name := range []string{"listpagefan1", "listpagefan2"} {
		s.register(t, name)
	}
	status, up1 := s.do(t, "GET", "/api/admin/users?page=1&pageSize=2", ownerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("读取后台用户第 1 页失败: %d", status)
	}
	if total, _ := up1["total"].(float64); int(total) != 3 {
		t.Fatalf("后台用户 total 应为 3: %v", up1)
	}
	if got := len(list(up1, "items")); got != 2 {
		t.Fatalf("后台用户第 1 页应有 2 条: %v", up1)
	}
	status, up2 := s.do(t, "GET", "/api/admin/users?page=2&pageSize=2", ownerToken, nil)
	if status != http.StatusOK || len(list(up2, "items")) != 1 {
		t.Fatalf("后台用户第 2 页应有 1 条: %d %v", status, up2)
	}
}

func TestCommentToggle(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "commentowner")

	status, created := s.do(t, "POST", "/api/docs", token, map[string]any{
		"kind": "article", "title": "关闭评论的文章", "content": "正文", "status": "published", "openComment": false,
	})
	if status != http.StatusCreated {
		t.Fatalf("创建关闭评论的文章失败: %d %v", status, created)
	}
	doc := obj(created, "doc")
	if doc["openComment"] != false {
		t.Fatalf("创建时应保留关闭评论设置: %v", doc)
	}
	docID := number(doc["id"])

	status, _ = s.do(t, "POST", "/api/docs/"+itoa(uint(docID))+"/comments", token, map[string]string{"content": "能评论吗"})
	if status != http.StatusForbidden {
		t.Fatalf("关闭评论后应返回 403，实际 %d", status)
	}

	status, updated := s.do(t, "PUT", "/api/docs/"+itoa(uint(docID)), token, map[string]any{
		"title": "重新打开评论", "content": "正文", "status": "published", "openComment": true,
	})
	if status != http.StatusOK || obj(updated, "doc")["openComment"] != true {
		t.Fatalf("重新打开评论失败: %d %v", status, updated)
	}
	status, comment := s.do(t, "POST", "/api/docs/"+itoa(uint(docID))+"/comments", token, map[string]string{"content": "现在可以了"})
	if status != http.StatusCreated {
		t.Fatalf("打开评论后应能评论: %d %v", status, comment)
	}

	status, defaultCreated := s.do(t, "POST", "/api/docs", token, map[string]any{
		"kind": "article", "title": "默认允许评论", "content": "正文", "status": "published",
	})
	if status != http.StatusCreated || obj(defaultCreated, "doc")["openComment"] != true {
		t.Fatalf("默认应允许评论: %d %v", status, defaultCreated)
	}
}

func TestWebSocketSubprotocolToken(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "wsprotocol")

	server := httptest.NewServer(s.handler)
	defer server.Close()
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/ws"
	dialer := websocket.Dialer{Subprotocols: []string{token}}
	conn, _, err := dialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("通过子协议建立 WebSocket 失败: %v", err)
	}
	defer conn.Close()
	if conn.Subprotocol() != token {
		t.Fatalf("服务端应回选 token 子协议, 实际 %q", conn.Subprotocol())
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	var ready map[string]any
	if err := conn.ReadJSON(&ready); err != nil || ready["type"] != "ready" {
		t.Fatalf("没有收到 WebSocket 就绪事件: %v %v", ready, err)
	}
}

func TestWebSocketCookieFallback(t *testing.T) {
	s := newTestAPI(t)
	_, cookie := s.registerFull(t, "wscookie", nil)

	server := httptest.NewServer(s.handler)
	defer server.Close()
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/ws"

	// 浏览器 WS 只能靠 folio_token Cookie 携带凭据：仅带 Cookie 的握手必须成功。
	header := http.Header{}
	header.Set("Cookie", cookie.Name+"="+cookie.Value)
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, header)
	if err != nil {
		t.Fatalf("仅带 cookie 的 WebSocket 握手应成功: %v", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	var ready map[string]any
	if err := conn.ReadJSON(&ready); err != nil || ready["type"] != "ready" {
		conn.Close()
		t.Fatalf("cookie 握手后没有收到就绪事件: %v %v", ready, err)
	}
	conn.Close()

	// 跨站 Origin + Cookie：CheckOrigin 是 cookie 凭据通道的最后防线，握手必须 403。
	badHeader := http.Header{}
	badHeader.Set("Cookie", cookie.Name+"="+cookie.Value)
	badHeader.Set("Origin", "https://evil.example")
	badConn, resp, err := websocket.DefaultDialer.Dial(wsURL, badHeader)
	if err == nil {
		badConn.Close()
		t.Fatal("跨站 Origin 的 cookie WebSocket 握手不应成功")
	}
	if resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("跨站 Origin 的 WebSocket 握手应返回 403，实际 %v (%v)", resp, err)
	}
}

func TestLegacyImageAndTextWebSocket(t *testing.T) {
	s := newTestAPI(t)
	senderToken, senderID := s.register(t, "msg_sender")
	receiverToken, receiverID := s.register(t, "msg_receiver")

	pngData, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAFgwJ/lK3Q6wAAAABJRU5ErkJggg==")
	if err != nil {
		t.Fatalf("解码测试图片失败: %v", err)
	}
	status, uploaded := s.upload(t, senderToken, "file", "chat.png", pngData)
	if status != http.StatusCreated {
		t.Fatalf("上传聊天图片失败: %d %v", status, uploaded)
	}
	imageURL, _ := uploaded["url"].(string)

	legacyRow(t, s, &models.Message{SenderID: senderID, ReceiverID: receiverID, Type: models.MessageImage, ImageURL: imageURL})
	status, old := s.do(t, "GET", "/api/messages/with/msg_sender", receiverToken, nil)
	if status != 200 || len(list(old, "items")) != 1 || list(old, "items")[0].(map[string]any)["imageURL"] != imageURL {
		t.Fatalf("历史图片不可读: %v", old)
	}
	_, oldList := s.do(t, "GET", "/api/messages/conversations", receiverToken, nil)
	if len(list(oldList, "items")) != 1 || list(oldList, "items")[0].(map[string]any)["lastMessage"] != "[图片]" {
		t.Fatal(oldList)
	}
	server := httptest.NewServer(s.handler)
	defer server.Close()
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/ws"
	// ?token= 查询串已移除，脚本类客户端改用 Authorization 头。
	wsHeader := http.Header{}
	wsHeader.Set("Authorization", "Bearer "+receiverToken)
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, wsHeader)
	if err != nil {
		t.Fatalf("建立 WebSocket 失败: %v", err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	var ready map[string]any
	if err := conn.ReadJSON(&ready); err != nil || ready["type"] != "ready" {
		t.Fatalf("没有收到 WebSocket 就绪事件: %v %v", ready, err)
	}

	status, sent := s.do(t, "POST", "/api/messages/with/msg_receiver", senderToken, map[string]string{
		"type": "image", "imageURL": imageURL, "content": "看这张图",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("不应再允许发图: %d", status)
	}
	status, _ = s.do(t, "POST", "/api/messages/with/msg_receiver", senderToken, map[string]string{"type": "text", "content": "图片", "imageURL": imageURL})
	if status != http.StatusBadRequest {
		t.Fatalf("文字消息不应携带图片: %d", status)
	}
	status, sent = s.do(t, "POST", "/api/messages/with/msg_receiver", senderToken, map[string]string{"content": "文字私信"})
	if status != http.StatusCreated {
		t.Fatalf("发送文字私信失败: %d %v", status, sent)
	}
	var event map[string]any
	if err := conn.ReadJSON(&event); err != nil {
		t.Fatalf("没有收到实时私信: %v", err)
	}
	message := obj(event, "message")
	if event["type"] != "message" || message["type"] != "text" || message["content"] != "文字私信" {
		t.Fatalf("实时私信内容不正确: %v", event)
	}

	status, conversations := s.do(t, "GET", "/api/messages/conversations", receiverToken, nil)
	if status != http.StatusOK {
		t.Fatalf("读取会话失败: %d", status)
	}
	items := list(conversations, "items")
	if len(items) != 1 || items[0].(map[string]any)["lastMessage"] != "文字私信" {
		t.Fatalf("会话预览应显示最新文字: %v", items)
	}

}

func TestWebSocketNotificationPush(t *testing.T) {
	s := newTestAPI(t)
	authorToken, authorCookie := s.registerFull(t, "pushauthor", nil)
	readerToken, _ := s.register(t, "pushreader")

	status, created := s.do(t, "POST", "/api/docs", authorToken, map[string]any{
		"kind": "article", "title": "等待点赞的文章", "content": "正文", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建文章失败: %d %v", status, created)
	}
	docID := uint(number(obj(created, "doc")["id"]))

	// 仿浏览器：只靠 folio_token Cookie 建立 WS，然后等点赞触发的通知推送。
	server := httptest.NewServer(s.handler)
	defer server.Close()
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/ws"
	header := http.Header{}
	header.Set("Cookie", authorCookie.Name+"="+authorCookie.Value)
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, header)
	if err != nil {
		t.Fatalf("建立 WebSocket 失败: %v", err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	var ready map[string]any
	if err := conn.ReadJSON(&ready); err != nil || ready["type"] != "ready" {
		t.Fatalf("没有收到 WebSocket 就绪事件: %v %v", ready, err)
	}

	status, liked := s.do(t, "POST", "/api/docs/"+itoa(docID)+"/like", readerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("点赞失败: %d %v", status, liked)
	}
	var event map[string]any
	if err := conn.ReadJSON(&event); err != nil {
		t.Fatalf("没有收到实时通知: %v", err)
	}
	if event["type"] != "notification" {
		t.Fatalf("实时事件类型应为 notification: %v", event)
	}
	payload := obj(event, "payload")
	if payload["type"] != models.NotifyLike || uint(number(payload["id"])) == 0 || payload["read"] != false {
		t.Fatalf("实时通知载荷不正确: %v", payload)
	}
	if payload["docID"] == nil || uint(number(payload["docID"])) != docID || payload["docKind"] != "article" || payload["docTitle"] != "等待点赞的文章" {
		t.Fatalf("实时通知应带回文档信息: %v", payload)
	}
	actor := obj(payload, "actor")
	if actor["username"] != "pushreader" || actor["nickname"] != "pushreader" {
		t.Fatalf("实时通知应带回 actor 简报: %v", payload)
	}
	if _, ok := payload["createdAt"].(string); !ok {
		t.Fatalf("实时通知应带回 createdAt: %v", payload)
	}

	// 推送的 id 必须与 /notifications 列表一致，前端才能零映射复用。
	status, data := s.do(t, "GET", "/api/notifications", authorToken, nil)
	if status != http.StatusOK {
		t.Fatalf("读取通知列表失败: %d", status)
	}
	items := list(data, "items")
	if len(items) == 0 {
		t.Fatalf("通知列表为空: %v", data)
	}
	if item := items[0].(map[string]any); uint(number(item["id"])) != uint(number(payload["id"])) {
		t.Fatalf("推送的通知 id 应与列表一致: push=%v list=%v", payload["id"], item["id"])
	}
}
