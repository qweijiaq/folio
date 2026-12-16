package handlers_test

import (
	"net/http"
	"strings"
	"testing"
)

// promoteAdmin 把注册用户提升为管理员并重新登录，返回带 admin 角色的令牌。
// 内容写入接口都挂 StaffOnly，测试资源 kind 必须先有管理员身份。
func (s *testAPI) promoteAdmin(t *testing.T, ownerToken, username string) string {
	t.Helper()
	_, id := s.register(t, username)
	if status, _ := s.do(t, "PUT", "/api/admin/users/"+itoa(id)+"/role", ownerToken, map[string]any{"role": "admin"}); status != http.StatusOK {
		t.Fatalf("提升管理员失败: %d", status)
	}
	// role 在 JWT 里，提权后必须重新登录换发带 admin 的新令牌。
	status, data := s.do(t, "POST", "/api/auth/login", "", map[string]string{
		"username": username,
		"password": "password123",
	})
	if status != http.StatusOK {
		t.Fatalf("管理员重新登录失败: %d %v", status, data)
	}
	adminToken, _ := data["token"].(string)
	if adminToken == "" {
		t.Fatalf("管理员登录未返回 token: %v", data)
	}
	return adminToken
}

// TestResourceKindsDoNotLeak 锁定 kind 收敛：
//   - 混合列表（文章/知识库/首页/时间线/sitemap/RSS）只收 article/doc，资源型 kind 不得漏进来；
func TestResourceKindsDoNotLeak(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, ownerID := s.register(t, "root")
	adminToken := s.promoteAdmin(t, ownerToken, "writer")

	// 各 seed 的词两两不共享任何双字组合（qaTerms 会做 bigram 切分），
	// 否则一条检索会因共享词素命中别的正常内容，让断言失真。
	seeds := []struct {
		kind, title, word string
	}{
		{"article", "普通文章", "甲乙丙"},
		{"doc", "普通文档", "丁戊己"},
	}
	for _, seed := range seeds {
		status, created := s.do(t, "POST", "/api/docs", adminToken, map[string]any{
			"kind": seed.kind, "title": seed.title, "content": seed.word + " 正文内容", "status": "published",
		})
		if status != http.StatusCreated {
			t.Fatalf("创建 %s 失败: %d %v", seed.kind, status, created)
		}
	}

	// 无 kind 参数的文章列表：只应有 article/doc。
	_, listAll := s.do(t, "GET", "/api/docs", "", nil)
	assertKindsOnly(t, "GET /api/docs", listAll, "article", "doc")

	_, articles := s.do(t, "GET", "/api/docs?kind=article", "", nil)
	assertKindsOnly(t, "GET /api/docs?kind=article", articles, "article")

	_, docs := s.do(t, "GET", "/api/docs?kind=doc", "", nil)
	assertKindsOnly(t, "GET /api/docs?kind=doc", docs, "doc")

	// 搜索覆盖全部内容型 kind：资源 kind 的专属词必须命中（普通文章同样命中）。
	for _, seed := range seeds[2:] {
		_, res := s.do(t, "GET", "/api/search?q="+seed.word, "", nil)
		hits := list(res, "items")
		if len(hits) == 0 {
			t.Errorf("搜索「%s」应命中 %s，实际 0 条", seed.word, seed.kind)
			continue
		}
		if kind, _ := hits[0].(map[string]any)["kind"].(string); kind != seed.kind {
			t.Errorf("搜索「%s」命中的应是 %s，实际 %s", seed.word, seed.kind, kind)
		}
	}
	if _, res := s.do(t, "GET", "/api/search?q=甲乙丙", "", nil); len(list(res, "items")) == 0 {
		t.Errorf("搜索普通文章应至少命中 1 条，实际 0")
	}

	// 首页：recent 只含 article、docs 只含 doc。
	_, home := s.do(t, "GET", "/api/site", "", nil)
	assertKindsOnly(t, "home.recent", map[string]any{"items": home["recent"]}, "article")
	assertKindsOnly(t, "home.docs", map[string]any{"items": home["docs"]}, "doc")

	legacyFAQ(t, s, ownerID, "常见问答", "庚辛壬", "published", "仅FAQ标签")
	_, tags := s.do(t, "GET", "/api/tags", "", nil)
	found := false
	for _, item := range list(tags, "items") {
		if item.(map[string]any)["name"] == "仅FAQ标签" {
			found = true
		}
	}
	if !found {
		t.Error("迁移后的文档应保留标签")
	}

	// RSS 与 sitemap：资源 kind 的标题不得出现。
	status, _, feed := s.raw(t, "GET", "/feed.xml", "")
	if status != http.StatusOK {
		t.Fatalf("RSS 状态异常: %d", status)
	}
	status, _, sitemap := s.raw(t, "GET", "/sitemap.xml", "")
	if status != http.StatusOK {
		t.Fatalf("sitemap 状态异常: %d", status)
	}
	for _, seed := range seeds[2:] {
		if strings.Contains(feed, seed.title) {
			t.Errorf("RSS 泄露了资源 kind 标题「%s」", seed.title)
		}
		if strings.Contains(sitemap, seed.title) {
			t.Errorf("sitemap 泄露了资源 kind 标题「%s」", seed.title)
		}
	}
}

func assertKindsOnly(t *testing.T, label string, body map[string]any, allowed ...string) {
	t.Helper()
	allow := map[string]bool{}
	for _, k := range allowed {
		allow[k] = true
	}
	for _, item := range list(body, "items") {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		kind, _ := m["kind"].(string)
		if kind != "" && !allow[kind] {
			t.Errorf("%s 出现了不该出现的 kind=%q", label, kind)
		}
	}
}
