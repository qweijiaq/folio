package handlers_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestDetailEndpoints404 锁定 §C1：详情接口对不存在的 id 必须 404 JSON，
// 且能区分"不存在/已删除"与"未发布/无权看"两档文案。
func TestDetailEndpoints404(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "root")
	adminToken := s.promoteAdmin(t, ownerToken, "writer")

	// 文章不存在：硬 404。
	status, data := s.do(t, "GET", "/api/docs/999999", "", nil)
	if status != http.StatusNotFound {
		t.Fatalf("不存在的文章应 404，实际 %d %v", status, data)
	}
	if msg, _ := data["error"].(string); !strings.Contains(msg, "不存在") {
		t.Fatalf("404 应带可读 error，实际 %q", msg)
	}

	// 草稿：作者本人能看，匿名是 404 且文案指向"未发布"。
	status, created := s.do(t, "POST", "/api/docs", adminToken, map[string]any{
		"kind": "article", "title": "草稿不对外", "content": "正文", "status": "draft",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建草稿失败: %d %v", status, created)
	}
	draftID := uint(number(obj(created, "doc")["id"]))
	if status, _ := s.do(t, "GET", fmt.Sprintf("/api/docs/%d", draftID), "", nil); status != http.StatusNotFound {
		t.Fatalf("匿名读草稿应 404，实际 %d", status)
	}
	status, data = s.do(t, "GET", fmt.Sprintf("/api/docs/%d", draftID), "", nil)
	if msg, _ := data["error"].(string); !strings.Contains(msg, "未发布") && !strings.Contains(msg, "下架") {
		t.Fatalf("草稿 404 文案应区分未发布，实际 %q", msg)
	}
	if status, _ := s.do(t, "GET", fmt.Sprintf("/api/docs/%d", draftID), adminToken, nil); status != http.StatusOK {
		t.Fatalf("作者本人读草稿应 200，实际 %d", status)
	}

	// 合集不存在。
	if status, _ := s.do(t, "GET", "/api/collections/999999", "", nil); status != http.StatusNotFound {
		t.Fatalf("不存在的合集应 404，实际 %d", status)
	}
	// 合集 id=0 这种非法值走参数校验，400 也满足"不得 200 空壳"的底线。
	if status, _ := s.do(t, "GET", "/api/collections/0", "", nil); status != http.StatusBadRequest && status != http.StatusNotFound {
		t.Fatalf("合集 id=0 应 400/404，实际 %d", status)
	}

	// 合集：私有合集对他人 404（区分"私有/无权"）。
	status, colCreated := s.do(t, "POST", "/api/collections", adminToken, map[string]any{
		"title": "只给自己看", "visibility": "private", "items": []any{},
	})
	if status != http.StatusCreated {
		t.Fatalf("创建私有合集失败: %d %v", status, colCreated)
	}
	colID := uint(number(obj(colCreated, "collection")["id"]))
	otherToken, _ := s.register(t, "reader")
	status, data = s.do(t, "GET", fmt.Sprintf("/api/collections/%d", colID), otherToken, nil)
	if status != http.StatusNotFound {
		t.Fatalf("他人读私有合集应 404，实际 %d", status)
	}
	if msg, _ := data["error"].(string); !strings.Contains(msg, "私有") && !strings.Contains(msg, "无权") {
		t.Fatalf("私有合集 404 文案应区分权限，实际 %q", msg)
	}

	// 用户不存在。
	if status, _ := s.do(t, "GET", "/api/users/no-such-user-xyz", "", nil); status != http.StatusNotFound {
		t.Fatalf("不存在的用户应 404，实际 %d", status)
	}

	// 合集(series)不存在。
	if status, _ := s.do(t, "GET", "/api/series/999999", "", nil); status != http.StatusNotFound {
		t.Fatalf("不存在的系列应 404，实际 %d", status)
	}

	// 媒体资源不存在。
	if status, _ := s.do(t, "GET", "/api/media/999999", "", nil); status != http.StatusNotFound {
		t.Fatalf("不存在的媒体应 404，实际 %d", status)
	}
}

// TestSPAUnknownRouteIs404 锁定 §C1 的前端半边：SSR/SPA 兜底对未知路由必须回 404
// 状态码，详情页记录不存在时也不能是 200 空壳。原先全部回 200，爬虫会把空页当有效页。
func TestSPAUnknownRouteIs404(t *testing.T) {
	s := newTestAPI(t)
	engine := seoTestEngine(t, s)

	cases := []struct {
		path string
		want int
	}{
		// 未知路由：没有任何分支认领 → 404。
		{path: "/this-page-does-not-exist", want: http.StatusNotFound},
		// 详情页 id 不存在 → 404（不再是 200 空壳 + 自指 canonical）。
		{path: "/articles/999999", want: http.StatusNotFound},
		{path: "/docs/999999", want: http.StatusNotFound},
		{path: "/series/999999", want: http.StatusNotFound},
		{path: "/collections/999999", want: http.StatusNotFound},
		{path: "/u/no-such-user-xyz", want: http.StatusNotFound},
		// 已知静态页仍是 200。
		{path: "/projects", want: http.StatusOK},
		{path: "/timeline", want: http.StatusOK},
		{path: "/faq", want: http.StatusOK},
		{path: "/shouts", want: http.StatusOK},
		{path: "/graph", want: http.StatusOK},
		{path: "/", want: http.StatusOK},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", tc.path, nil)
		req.Host = "example.com"
		engine.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s 应返回 %d，实际 %d", tc.path, tc.want, rec.Code)
		}
	}
}

// TestSoft404HasNoCanonical 验证 404 页面不自指 canonical：
// 自指 canonical 会把死链固化成规范地址，正是这次要修掉的 SEO 毒点。
func TestSoft404HasNoCanonical(t *testing.T) {
	s := newTestAPI(t)
	engine := seoTestEngine(t, s)

	for _, path := range []string{"/articles/999999", "/unknown-route-abc"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", path, nil)
		req.Host = "example.com"
		engine.ServeHTTP(rec, req)
		body := rec.Body.String()
		if strings.Contains(body, `rel="canonical"`) {
			t.Errorf("%s 是 404 页，不应带 canonical: %s", path, body)
		}
		if !strings.Contains(body, "noindex") {
			t.Errorf("%s 应带 noindex: %s", path, body)
		}
	}
}

// TestServeIndexMissingIndexStill404 保证读不到 index.html 时仍是 404 而不是空 200。
func TestServeIndexMissingIndexStill404(t *testing.T) {
	s := newTestAPI(t)
	dist := t.TempDir()
	// 故意不写 index.html。走真实引擎，让 gin 把状态码落进 recorder
	// （直接调 ServeIndex + CreateTestContext 时，仅 c.Status 不会刷写到 recorder）。
	engine := gin.New()
	engine.NoRoute(func(c *gin.Context) { s.api.ServeIndex(c, dist) })
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/articles/1", nil)
	req.Host = "example.com"
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("缺少 index.html 应 404，实际 %d", rec.Code)
	}
	if _, err := os.Stat(filepath.Join(dist, "index.html")); err == nil {
		t.Fatal("测试目录不应存在 index.html")
	}
}
