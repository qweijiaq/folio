package handlers_test

import (
	"net/http"
	"testing"
)

// 第 11 条：搜索此前只覆盖文章+文档，FAQ/书单/报告整类搜不到。
// 这里造一条 FAQ，断言关键词能命中，且 counts 里带上 faq 键。
func TestSearchCoversResourceKinds(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "searchkinds")
	stamp := "独一无二检索词"
	status, _ := s.do(t, "POST", "/api/docs", token, map[string]any{
		"kind": "faq", "title": stamp + " 的问答", "content": stamp + " 的答案正文", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建 FAQ 失败: %d", status)
	}
	status, _ = s.do(t, "POST", "/api/docs", token, map[string]any{
		"kind": "reading", "title": stamp + " 的书目", "content": stamp + " 短评", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建书单失败: %d", status)
	}

	status, res := s.do(t, "GET", "/api/search?q="+stamp, "", nil)
	if status != http.StatusOK {
		t.Fatalf("搜索失败: %d", status)
	}
	items := list(res, "items")
	if len(items) < 2 {
		t.Fatalf("FAQ 与书单都应被搜到，实际 %d 条: %v", len(items), res)
	}
	counts := obj(res, "counts")
	if number(counts["faq"]) < 1 || number(counts["reading"]) < 1 {
		t.Fatalf("counts 应含 faq/reading 计数: %v", counts)
	}

	// 指定 kind=faq 只回问答。
	status, only := s.do(t, "GET", "/api/search?q="+stamp+"&kind=faq", "", nil)
	if status != http.StatusOK {
		t.Fatalf("按 kind 搜索失败: %d", status)
	}
	for _, raw := range list(only, "items") {
		if raw.(map[string]any)["kind"] != "faq" {
			t.Fatalf("kind=faq 过滤失效: %v", raw)
		}
	}
}
