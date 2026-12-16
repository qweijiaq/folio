package handlers_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"folio/server/cache"
	"folio/server/config"
	"folio/server/db"
	"folio/server/handlers"
	"folio/server/models"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type testAPI struct {
	handler   http.Handler
	api       *handlers.API
	uploadDir string
}

type recordingMailer struct {
	messages chan mailMessage
}

type mailMessage struct {
	to      string
	subject string
	body    string
}

func (m *recordingMailer) Enabled() bool { return true }

func (m *recordingMailer) Send(_ context.Context, to, subject, body string) error {
	m.messages <- mailMessage{to: to, subject: subject, body: body}
	return nil
}

func newTestAPI(t *testing.T, configure ...func(*config.Config)) *testAPI {
	t.Helper()
	gin.SetMode(gin.TestMode)
	uploadDir := filepath.Join(t.TempDir(), "uploads")
	cfg := config.Config{
		Secret:      "test-secret",
		DBDriver:    "sqlite",
		DBPath:      filepath.Join(t.TempDir(), "folio-test.db"),
		Demo:        false,
		SiteName:    "测试站",
		SiteOwner:   "tester",
		UploadDir:   uploadDir,
		MaxUploadMB: 10,
	}
	for _, fn := range configure {
		fn(&cfg)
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
	api := handlers.New(gdb, cfg, cache.New("", "", 0))
	r := gin.New()
	api.Routes(r)
	return &testAPI{handler: r, api: api, uploadDir: uploadDir}
}

func (s *testAPI) raw(t *testing.T, method, path, token string) (int, http.Header, string) {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	req.Host = "example.com"
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	return rec.Code, rec.Header(), rec.Body.String()
}

func (s *testAPI) do(t *testing.T, method, path, token string, body any) (int, map[string]any) {
	t.Helper()
	var req *http.Request
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("序列化请求失败: %v", err)
		}
		req = httptest.NewRequest(method, path, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	out := map[string]any{}
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Logf("非 JSON 响应 (%d): %s", rec.Code, rec.Body.String())
		}
	}
	return rec.Code, out
}

func (s *testAPI) register(t *testing.T, username string) (string, uint) {
	t.Helper()
	status, data := s.do(t, "POST", "/api/auth/register", "", map[string]string{
		"username": username,
		"nickname": username,
		"email":    username + "@example.com",
		"password": "password123",
	})
	if status != http.StatusCreated {
		t.Fatalf("注册 %s 失败: %d %v", username, status, data)
	}
	token, _ := data["token"].(string)
	user, _ := data["user"].(map[string]any)
	return token, uint(user["id"].(float64))
}

// registerFull 注册用户并返回访问令牌与会话 Cookie，用于验证 httpOnly Cookie 链路。
func (s *testAPI) registerFull(t *testing.T, username string, headers map[string]string) (string, *http.Cookie) {
	t.Helper()
	payload, err := json.Marshal(map[string]string{
		"username": username,
		"nickname": username,
		"email":    username + "@example.com",
		"password": "password123",
	})
	if err != nil {
		t.Fatalf("序列化注册请求失败: %v", err)
	}
	req := httptest.NewRequest("POST", "/api/auth/register", bytes.NewReader(payload))
	req.Host = "example.com"
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("注册 %s 失败: %d %s", username, rec.Code, rec.Body.String())
	}
	data := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &data)
	token, _ := data["token"].(string)
	cookies := rec.Result().Cookies()
	for _, ck := range cookies {
		if ck.Name == "folio_token" {
			return token, ck
		}
	}
	t.Fatalf("注册响应缺少 folio_token Cookie: %v", cookies)
	return "", nil
}

// doWithCookie 只带会话 Cookie（可选 Origin 头）发请求，模拟浏览器行为。
func (s *testAPI) doWithCookie(t *testing.T, method, path string, cookie *http.Cookie, origin string, body any) (int, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("序列化请求失败: %v", err)
		}
		reader = bytes.NewReader(payload)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Host = "example.com"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	out := map[string]any{}
	if rec.Body.Len() > 0 {
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
	}
	return rec.Code, out
}

func (s *testAPI) upload(t *testing.T, token, field, filename string, content []byte) (int, map[string]any) {
	t.Helper()
	return s.uploadTo(t, "/api/images", token, field, filename, content)
}

func (s *testAPI) uploadTo(t *testing.T, path, token, field, filename string, content []byte) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile(field, filename)
	if err != nil {
		t.Fatalf("创建上传表单失败: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("写入上传内容失败: %v", err)
	}
	writer.Close()

	req := httptest.NewRequest("POST", path, &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	out := map[string]any{}
	if rec.Body.Len() > 0 {
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
	}
	return rec.Code, out
}

func obj(m map[string]any, key string) map[string]any {
	v, _ := m[key].(map[string]any)
	return v
}

func list(m map[string]any, key string) []any {
	v, _ := m[key].([]any)
	return v
}

func number(v any) float64 {
	n, _ := v.(float64)
	return n
}

func TestRolePermissions(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, ownerID := s.register(t, "owner")
	writerToken, writerID := s.register(t, "writer")
	viewerToken, _ := s.register(t, "viewer")

	status, _ := s.do(t, "POST", "/api/docs", writerToken, map[string]any{
		"kind": "article", "title": "普通用户不能写", "content": "x", "status": "published",
	})
	if status != http.StatusForbidden {
		t.Fatalf("普通用户发布应返回 403，实际 %d", status)
	}

	status, _ = s.do(t, "PUT", "/api/admin/users/"+itoa(writerID)+"/role", ownerToken, map[string]any{"role": "admin"})
	if status != http.StatusOK {
		t.Fatalf("超级管理员设置管理员失败: %d", status)
	}

	status, created := s.do(t, "POST", "/api/docs", writerToken, map[string]any{
		"kind": "article", "title": "管理员可以写", "content": "x", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("管理员发布失败: %d %v", status, created)
	}

	status, _ = s.do(t, "GET", "/api/admin/users", writerToken, nil)
	if status != http.StatusForbidden {
		t.Fatalf("管理员不应能管理用户，实际 %d", status)
	}
	status, _ = s.do(t, "GET", "/api/admin/dashboard", writerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("管理员应能查看数据看板，实际 %d", status)
	}
	status, _ = s.do(t, "GET", "/api/admin/dashboard", viewerToken, nil)
	if status != http.StatusForbidden {
		t.Fatalf("普通用户不应能查看数据看板，实际 %d", status)
	}

	status, _ = s.do(t, "PUT", "/api/admin/users/"+itoa(ownerID)+"/role", ownerToken, map[string]any{"role": "user"})
	if status != http.StatusBadRequest {
		t.Fatalf("超级管理员不应能修改自己的角色，实际 %d", status)
	}
	status, _ = s.do(t, "PUT", "/api/admin/users/"+itoa(writerID)+"/role", ownerToken, map[string]any{"role": "super_admin"})
	if status != http.StatusBadRequest {
		t.Fatalf("不应能创建第二个超级管理员，实际 %d", status)
	}

	status, _ = s.do(t, "PUT", "/api/admin/users/"+itoa(writerID)+"/role", ownerToken, map[string]any{"role": "user"})
	if status != http.StatusOK {
		t.Fatalf("取消管理员失败: %d", status)
	}
	status, _ = s.do(t, "POST", "/api/docs", writerToken, map[string]any{
		"kind": "article", "title": "降级后不能写", "content": "x", "status": "draft",
	})
	if status != http.StatusForbidden {
		t.Fatalf("降级后发布应返回 403，实际 %d", status)
	}
}

func TestUnifiedDocumentFlow(t *testing.T) {
	s := newTestAPI(t)
	aliceToken, _ := s.register(t, "alice")
	bobToken, bobID := s.register(t, "bob")

	title := "统一内容测试"
	status, created := s.do(t, "POST", "/api/docs", aliceToken, map[string]any{
		"kind":    "article",
		"title":   title,
		"content": "## 正文\n\n测试内容。",
		"status":  "published",
		"tags":    []string{"测试", "统一"},
	})
	if status != http.StatusCreated {
		t.Fatalf("创建文章失败: %d %v", status, created)
	}
	docID := uint(number(obj(created, "doc")["id"]))

	status, detail := s.do(t, "GET", "/api/docs/"+itoa(docID), bobToken, nil)
	if status != http.StatusOK || detail["doc"].(map[string]any)["title"] != title {
		t.Fatalf("读取文章失败: %d %v", status, detail)
	}
	if detail["liked"] != false {
		t.Fatalf("新文章不应已点赞: %v", detail["liked"])
	}

	status, liked := s.do(t, "POST", "/api/docs/"+itoa(docID)+"/like", bobToken, nil)
	if status != http.StatusOK || liked["liked"] != true || number(liked["likeCount"]) != 1 {
		t.Fatalf("点赞失败: %d %v", status, liked)
	}
	status, faved := s.do(t, "POST", "/api/docs/"+itoa(docID)+"/favorite", bobToken, nil)
	if status != http.StatusOK || faved["favorited"] != true || faved["favoriteCount"] != nil {
		t.Fatalf("收藏失败: %d %v", status, faved)
	}

	status, commented := s.do(t, "POST", "/api/docs/"+itoa(docID)+"/comments", bobToken, map[string]any{"content": "第一条评论"})
	if status != http.StatusCreated {
		t.Fatalf("评论失败: %d %v", status, commented)
	}
	commentID := uint(number(obj(commented, "comment")["id"]))
	status, _ = s.do(t, "POST", "/api/docs/"+itoa(docID)+"/comments", aliceToken, map[string]any{
		"content":  "回复评论",
		"parentID": commentID,
	})
	if status != http.StatusCreated {
		t.Fatalf("回复失败: %d", status)
	}
	status, comments := s.do(t, "GET", "/api/docs/"+itoa(docID)+"/comments", "", nil)
	items := list(comments, "items")
	if status != http.StatusOK || len(items) != 1 {
		t.Fatalf("评论列表异常: %d %v", status, comments)
	}
	replies, _ := items[0].(map[string]any)["replies"].([]any)
	if len(replies) != 1 {
		t.Fatalf("回复未挂到根评论: %v", items[0])
	}

	status, _ = s.do(t, "POST", "/api/messages/with/alice", bobToken, map[string]any{"content": "你好"})
	if status != http.StatusCreated {
		t.Fatalf("发送私信失败: %d", status)
	}
	status, inbox := s.do(t, "GET", "/api/inbox", aliceToken, nil)
	if status != http.StatusOK || number(inbox["messages"]) < 1 || number(inbox["notifications"]) < 1 {
		t.Fatalf("收件箱异常: %d %v", status, inbox)
	}
	status, notifications := s.do(t, "GET", "/api/notifications", aliceToken, nil)
	if status != http.StatusOK || len(list(notifications, "items")) == 0 {
		t.Fatalf("通知列表异常: %d %v", status, notifications)
	}

	status, search := s.do(t, "GET", "/api/docs?q="+url.QueryEscape(title), "", nil)
	if status != http.StatusOK || !containsDoc(list(search, "items"), docID) {
		t.Fatalf("搜索未找到新文章: %d %v", status, search)
	}

	status, _ = s.do(t, "PUT", "/api/docs/"+itoa(docID), bobToken, map[string]any{
		"title": "越权修改", "content": "x", "status": "published",
	})
	if status != http.StatusForbidden {
		t.Fatalf("越权编辑应返回 403，实际 %d", status)
	}

	status, _ = s.do(t, "DELETE", "/api/docs/"+itoa(docID), aliceToken, nil)
	if status != http.StatusOK {
		t.Fatalf("删除文章失败: %d", status)
	}
	status, _ = s.do(t, "GET", "/api/docs/"+itoa(docID), "", nil)
	if status != http.StatusNotFound {
		t.Fatalf("删除后应返回 404，实际 %d", status)
	}

	pngData, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAFgwJ/lK3Q6wAAAABJRU5ErkJggg==")
	if err != nil {
		t.Fatalf("解码测试图片失败: %v", err)
	}

	bobImagePath := filepath.Join(s.uploadDir, "bob.png")
	if err := os.MkdirAll(s.uploadDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bobImagePath, pngData, 0600); err != nil {
		t.Fatal(err)
	}
	legacyRow(t, s, &models.Image{UserID: bobID, Provider: "local", Path: "bob.png"})
	status, _ = s.do(t, "DELETE", "/api/admin/users/"+itoa(bobID), aliceToken, nil)
	if status != http.StatusOK {
		t.Fatalf("管理员删除用户失败: %d", status)
	}
	status, _ = s.do(t, "GET", "/api/users/bob", "", nil)
	if status != http.StatusNotFound {
		t.Fatalf("删除用户后应返回 404，实际 %d", status)
	}
	for _, model := range []any{&models.FavoriteFolder{}, &models.ViewHistory{}, &models.UserSetting{}, &models.NoticeRead{}, &models.Image{}} {
		var remaining int64
		s.api.DB.Model(model).Where("user_id = ?", bobID).Count(&remaining)
		if remaining != 0 {
			t.Fatalf("删除用户后仍残留 %T: %d", model, remaining)
		}
	}
	if _, err := os.Stat(bobImagePath); !os.IsNotExist(err) {
		t.Fatalf("删除用户后图片文件仍然存在: %v", err)
	}
}

func TestDocumentTreeCascade(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "carol")

	status, parent := s.do(t, "POST", "/api/docs", token, map[string]any{
		"kind": "doc", "title": "父文档", "content": "父", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建父文档失败: %d %v", status, parent)
	}
	parentID := uint(number(obj(parent, "doc")["id"]))
	status, child := s.do(t, "POST", "/api/docs", token, map[string]any{
		"kind": "doc", "title": "子文档", "content": "子", "status": "published", "parentID": parentID,
	})
	if status != http.StatusCreated {
		t.Fatalf("创建子文档失败: %d %v", status, child)
	}
	childID := uint(number(obj(child, "doc")["id"]))
	status, tree := s.do(t, "GET", "/api/doc-tree", "", nil)
	if status != http.StatusOK || len(list(tree, "items")) != 2 {
		t.Fatalf("文档树异常: %d %v", status, tree)
	}

	status, _ = s.do(t, "DELETE", "/api/docs/"+itoa(parentID), token, nil)
	if status != http.StatusOK {
		t.Fatalf("删除父文档失败: %d", status)
	}
	status, _ = s.do(t, "GET", "/api/docs/"+itoa(childID), "", nil)
	if status != http.StatusNotFound {
		t.Fatalf("子文档应被级联删除，实际 %d", status)
	}
	status, tree = s.do(t, "GET", "/api/doc-tree", "", nil)
	if status != http.StatusOK || len(list(tree, "items")) != 0 {
		t.Fatalf("文档树未清空: %d %v", status, tree)
	}
}

func TestAuthGuards(t *testing.T) {
	s := newTestAPI(t)
	status, _ := s.do(t, "GET", "/api/me", "", nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("未登录访问 /me 应返回 401，实际 %d", status)
	}
	status, _ = s.do(t, "POST", "/api/docs", "", map[string]any{"title": "x", "content": "x"})
	if status != http.StatusUnauthorized {
		t.Fatalf("未登录创建文档应返回 401，实际 %d", status)
	}
	status, _ = s.do(t, "POST", "/api/auth/register", "", map[string]string{
		"username": "x", "password": "password123",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("非法用户名应返回 400，实际 %d", status)
	}
	s.register(t, "dave")
	status, _ = s.do(t, "POST", "/api/auth/register", "", map[string]string{
		"username": "dave", "password": "password123",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("重复用户名应返回 400，实际 %d", status)
	}
}

func TestAuthCookieIsHttpOnly(t *testing.T) {
	s := newTestAPI(t)
	token, cookie := s.registerFull(t, "cookiefirst", nil)
	if token == "" {
		t.Fatal("注册响应应保留 token 字段供脚本与测试使用")
	}
	if !cookie.HttpOnly {
		t.Fatal("folio_token Cookie 必须是 HttpOnly，防止脚本读取会话令牌")
	}
	if cookie.Path != "/" {
		t.Fatalf("folio_token Cookie 的 Path 应为 /，实际 %q", cookie.Path)
	}
	if cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("folio_token Cookie 的 SameSite 应为 Lax，实际 %v", cookie.SameSite)
	}
	if cookie.MaxAge <= 0 {
		t.Fatalf("folio_token Cookie 应带 30 天 Max-Age，实际 %d", cookie.MaxAge)
	}
	// 明文 http 请求不带 Secure；经 https 代理（X-Forwarded-Proto）签发时必须带 Secure。
	_, httpsCookie := s.registerFull(t, "cookiesecure", map[string]string{"X-Forwarded-Proto": "https"})
	if !httpsCookie.Secure {
		t.Fatal("HTTPS 请求签发的 folio_token Cookie 必须带 Secure")
	}
}

func TestCookieOnlyWriteRequestPasses(t *testing.T) {
	s := newTestAPI(t)
	_, cookie := s.registerFull(t, "cookieonly", nil)
	// 无 Authorization 头、仅带 Cookie：写请求应通过（无 Origin 头不做 CSRF 拦截）。
	status, data := s.doWithCookie(t, "PUT", "/api/me", cookie, "", map[string]string{
		"nickname": "Cookie 会话", "bio": "",
	})
	if status != http.StatusOK {
		t.Fatalf("仅带 cookie 的写请求应通过: %d %v", status, data)
	}
	user := obj(data, "user")
	if user["nickname"] != "Cookie 会话" {
		t.Fatalf("cookie 会话应能修改资料，实际 %v", data)
	}
	// 不带 cookie 时仍然 401。
	if status, _ := s.do(t, "GET", "/api/me", "", nil); status != http.StatusUnauthorized {
		t.Fatalf("未登录访问 /me 应返回 401，实际 %d", status)
	}
}

func TestCrossSiteCookieWriteBlocked(t *testing.T) {
	s := newTestAPI(t)
	token, cookie := s.registerFull(t, "csrfuser", nil)
	// 跨站 Origin + cookie 写请求：必须 403，防止第三方页面借会话操作。
	status, data := s.doWithCookie(t, "PUT", "/api/me", cookie, "https://evil.example", map[string]string{
		"nickname": "被劫持", "bio": "",
	})
	if status != http.StatusForbidden {
		t.Fatalf("跨站 cookie 写请求应返回 403，实际 %d", status)
	}
	if data["error"] != "跨站请求已被阻止" {
		t.Fatalf("跨站写请求的错误文案不正确: %v", data)
	}
	// 同源 Origin 放行。
	if status, data := s.doWithCookie(t, "PUT", "/api/me", cookie, "http://example.com", map[string]string{
		"nickname": "同源正常", "bio": "",
	}); status != http.StatusOK {
		t.Fatalf("同源 cookie 写请求应通过: %d %v", status, data)
	}
	// Authorization 头认证不受 CSRF 限制（脚本与 api_test 兼容）。
	req := httptest.NewRequest("PUT", "/api/me", strings.NewReader(`{"nickname":"脚本改名","bio":""}`))
	req.Host = "example.com"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("Bearer 认证不受 Origin 限制，实际 %d %s", rec.Code, rec.Body.String())
	}
	// 跨站 cookie 的 GET 请求不受影响（安全方法）。
	if status, _ := s.doWithCookie(t, "GET", "/api/me", cookie, "https://evil.example", nil); status != http.StatusOK {
		t.Fatalf("跨站 cookie GET 应返回 200，实际 %d", status)
	}
}

func TestImageUpload(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "imageowner")
	readerToken, _ := s.register(t, "imagereader")

	pngData, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAFgwJ/lK3Q6wAAAABJRU5ErkJggg==")
	if err != nil {
		t.Fatalf("解码测试图片失败: %v", err)
	}

	readerData, err := base64.StdEncoding.DecodeString("R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7")
	if err != nil {
		t.Fatalf("解码读者测试图片失败: %v", err)
	}
	status, readerImage := s.upload(t, readerToken, "file", "reader.gif", readerData)
	if status != http.StatusForbidden {
		t.Fatalf("读者不应能上传聊天图片，实际 %d %v", status, readerImage)
	}

	status, first := s.upload(t, ownerToken, "file", "tiny.png", pngData)
	if status != http.StatusCreated {
		t.Fatalf("上传图片失败: %d %v", status, first)
	}
	image, _ := first["image"].(map[string]any)
	imageURL, _ := first["url"].(string)
	imageID := uint(number(image["id"]))
	if image["provider"] != "local" {
		t.Fatalf("默认图片应存本地，实际 %v", image["provider"])
	}
	if !strings.HasPrefix(imageURL, "/uploads/") {
		t.Fatalf("图片 URL 异常: %s", imageURL)
	}
	diskPath := filepath.Join(s.uploadDir, strings.TrimPrefix(imageURL, "/uploads/"))
	if _, err := os.Stat(diskPath); err != nil {
		t.Fatalf("图片文件未落盘: %v", err)
	}

	status, second := s.upload(t, ownerToken, "file", "tiny-copy.png", pngData)
	if status != http.StatusOK || second["url"] != imageURL {
		t.Fatalf("重复图片应命中秒传: %d %v", status, second)
	}

	status, list := s.do(t, "GET", "/api/images", ownerToken, nil)
	if status != http.StatusOK || len(list["items"].([]any)) != 1 {
		t.Fatalf("图库只应包含管理员上传的图片: %d %v", status, list)
	}
	status, _ = s.do(t, "GET", "/api/images", readerToken, nil)
	if status != http.StatusForbidden {
		t.Fatalf("读者不应能看到图片库，实际 %d", status)
	}

	status, _ = s.do(t, "DELETE", "/api/images/"+itoa(imageID), ownerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("删除图片失败: %d", status)
	}
	if _, err := os.Stat(diskPath); !os.IsNotExist(err) {
		t.Fatalf("删除图片后文件仍然存在: %v", err)
	}
}

func TestDocumentAttachments(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "attachmentowner")
	readerToken, _ := s.register(t, "attachmentreader")

	status, data := s.uploadTo(t, "/api/attachments", ownerToken, "file", "手册.pdf", []byte("%PDF-1.4 folio attachment test"))
	if status != http.StatusCreated {
		t.Fatalf("上传附件失败: %d %v", status, data)
	}
	fileAttachment := obj(data, "attachment")
	if fileAttachment["kind"] != "file" || fileAttachment["title"] != "手册.pdf" {
		t.Fatalf("附件上传结果不正确: %v", fileAttachment)
	}
	if !strings.HasPrefix(fmt.Sprint(fileAttachment["url"]), "/uploads/attachments/") {
		t.Fatalf("附件 URL 异常: %v", fileAttachment)
	}

	status, data = s.uploadTo(t, "/api/attachments", readerToken, "file", "reader.pdf", []byte("%PDF-1.4 reader"))
	if status != http.StatusForbidden {
		t.Fatalf("读者不应能上传附件，实际 %d %v", status, data)
	}

	status, data = s.do(t, "POST", "/api/docs", ownerToken, map[string]any{
		"kind": "article", "title": "带附件的文章", "content": "这是一篇带附件的文章正文。", "status": "published",
		"attachments": []map[string]any{
			{"kind": "file", "title": fileAttachment["title"], "url": fileAttachment["url"], "size": fileAttachment["size"], "mime": fileAttachment["mime"]},
			{"kind": "link", "title": "项目主页", "url": "https://folio.weijia.asia"},
		},
	})
	if status != http.StatusCreated {
		t.Fatalf("创建带附件内容失败: %d %v", status, data)
	}
	docID := uint(number(obj(data, "doc")["id"]))

	status, data = s.do(t, "GET", fmt.Sprintf("/api/docs/%d", docID), "", nil)
	if status != http.StatusOK {
		t.Fatalf("读取带附件内容失败: %d %v", status, data)
	}
	attachments, _ := obj(data, "doc")["attachments"].([]any)
	if len(attachments) != 2 {
		t.Fatalf("附件没有正确保存: %v", attachments)
	}
	if attachments[0].(map[string]any)["kind"] != "file" || attachments[1].(map[string]any)["kind"] != "link" {
		t.Fatalf("附件类型不正确: %v", attachments)
	}

	status, data = s.do(t, "PUT", fmt.Sprintf("/api/docs/%d", docID), ownerToken, map[string]any{
		"title": "带附件的文章", "content": "这是一篇带附件的文章正文。", "status": "published",
		"attachments": []map[string]any{{"kind": "link", "title": "只保留链接", "url": "https://example.com"}},
	})
	if status != http.StatusOK {
		t.Fatalf("更新附件失败: %d %v", status, data)
	}
	attachments, _ = obj(data, "doc")["attachments"].([]any)
	if len(attachments) != 1 || attachments[0].(map[string]any)["title"] != "只保留链接" {
		t.Fatalf("附件更新结果不正确: %v", attachments)
	}

	status, _ = s.do(t, "POST", "/api/docs", ownerToken, map[string]any{
		"kind": "article", "title": "非法附件", "content": "正文足够长。", "status": "published",
		"attachments": []map[string]any{{"kind": "link", "title": "坏链接", "url": "javascript:alert(1)"}},
	})
	if status != http.StatusBadRequest {
		t.Fatalf("非法附件链接应被拒绝，实际 %d", status)
	}
}
