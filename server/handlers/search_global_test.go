package handlers_test

import (
	"folio/server/models"
	"net/http"
	"testing"
)

// 全站搜索要覆盖「文章之外」的资源：资源库、外链作品、项目，并各自成组。
func TestGlobalSearchGroupsAcrossResources(t *testing.T) {
	s := newTestAPI(t)
	rootToken, _ := s.register(t, "gsroot")
	adminToken := s.promoteAdmin(t, rootToken, "gsstaff")

	stamp := "星轨检索词"
	legacyRow(t, s, &models.ExternalWork{Title: stamp, Channel: "watch", SourceURL: "https://example.com/old", Visible: true})

	// 文章
	if status, _ := s.do(t, "POST", "/api/docs", adminToken, map[string]any{
		"kind": "article", "title": stamp + " 的文章", "content": stamp, "status": "published",
	}); status != http.StatusCreated {
		t.Fatalf("建文章失败: %d", status)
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
	if len(groups) != 2 {
		t.Fatalf("应命中文章和项目两组，实际 %d: %v", len(groups), res)
	}
	seen := map[string]bool{}
	for _, raw := range groups {
		g := raw.(map[string]any)
		seen[g["key"].(string)] = true
	}
	for _, key := range []string{"document", "project"} {
		if !seen[key] {
			t.Fatalf("分组缺少 %s: %v", key, seen)
		}
	}
}
