package handlers_test

import (
	"net/http"
	"testing"
)

// 全站搜索要覆盖「文章之外」的资源：资源库、外链作品、项目，并各自成组。
func TestGlobalSearchGroupsAcrossResources(t *testing.T) {
	s := newTestAPI(t)
	rootToken, _ := s.register(t, "gsroot")
	adminToken := s.promoteAdmin(t, rootToken, "gsstaff")

	stamp := "星轨检索词"

	// 文章
	if status, _ := s.do(t, "POST", "/api/docs", adminToken, map[string]any{
		"kind": "article", "title": stamp + " 的文章", "content": stamp, "status": "published",
	}); status != http.StatusCreated {
		t.Fatalf("建文章失败: %d", status)
	}
	// 外链作品（带标签）
	if status, _ := s.do(t, "POST", "/api/admin/works", adminToken, map[string]any{
		"channel": "watch", "title": stamp + " 的观止",
		"sourceURL": "https://cdn.example.com/report/9/index.html",
		"tags":      []string{"影音"},
	}); status != http.StatusCreated {
		t.Fatalf("建外链作品失败: %d", status)
	}
	// 项目
	if status, _ := s.do(t, "POST", "/api/admin/projects", adminToken, map[string]any{
		"title": stamp + " 的项目", "summary": stamp, "url": "https://example.com/p",
	}); status != http.StatusCreated {
		t.Fatalf("建项目失败: %d", status)
	}

	status, res := s.do(t, "GET", "/api/search/all?q="+stamp, "", nil)
	if status != http.StatusOK {
		t.Fatalf("聚合搜索失败: %d %v", status, res)
	}
	groups, _ := res["groups"].([]any)
	if len(groups) < 3 {
		t.Fatalf("应至少命中 文章/项目/作品 三组，实际 %d: %v", len(groups), res)
	}
	seen := map[string]bool{}
	for _, raw := range groups {
		g := raw.(map[string]any)
		seen[g["key"].(string)] = true
	}
	for _, key := range []string{"document", "project", "work"} {
		if !seen[key] {
			t.Fatalf("分组缺少 %s: %v", key, seen)
		}
	}
}

// 标签检索：作品带标签时，按标签词也能搜到；隐藏作品不出现。
func TestGlobalSearchTagsAndVisibility(t *testing.T) {
	s := newTestAPI(t)
	rootToken, _ := s.register(t, "gstroot")
	adminToken := s.promoteAdmin(t, rootToken, "gststaff")

	if status, created := s.do(t, "POST", "/api/admin/works", adminToken, map[string]any{
		"channel": "trajectory", "title": "某人的十年",
		"sourceURL": "https://cdn.example.com/trajectory/3/index.html",
		"tags":      []string{"独有标签X"},
	}); status != http.StatusCreated {
		t.Fatalf("建作品失败: %d", status)
	} else if created["work"].(map[string]any)["tags"] == nil {
		t.Fatalf("作品应保存标签: %v", created)
	}

	// 按标签词搜得到。
	_, res := s.do(t, "GET", "/api/search/all?q=独有标签X", "", nil)
	found := false
	for _, raw := range res["groups"].([]any) {
		if raw.(map[string]any)["key"] == "work" {
			found = true
		}
	}
	if !found {
		t.Fatalf("按标签应命中作品: %v", res)
	}

	// 隐藏后不再出现。
	var workID uint
	_, list := s.do(t, "GET", "/api/admin/works", adminToken, nil)
	workID = uint(number(list["items"].([]any)[0].(map[string]any)["id"]))
	s.do(t, "PUT", "/api/admin/works/"+itoa(workID), adminToken, map[string]any{"visible": false})
	_, hidden := s.do(t, "GET", "/api/search/all?q=独有标签X", "", nil)
	for _, raw := range hidden["groups"].([]any) {
		if raw.(map[string]any)["key"] == "work" {
			t.Fatalf("隐藏作品不应出现在搜索: %v", hidden)
		}
	}
}
