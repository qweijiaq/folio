package handlers_test

import (
	"net/http"
	"testing"
)

// 这里造一条 FAQ，断言关键词能命中，且 counts 里带上 doc 键。
func TestSearchCoversResourceKinds(t *testing.T) {
	s := newTestAPI(t)
	token, ownerID := s.register(t, "searchkinds")
	stamp := "独一无二检索词"
	legacyFAQ(t, s, ownerID, stamp+" 的问答", stamp+" 的答案正文", "published")
	status, _ := s.do(t, "POST", "/api/docs", token, map[string]any{
		"kind": "article", "title": stamp + " 的书目", "content": stamp + " 短评", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建文章失败: %d", status)
	}

	status, res := s.do(t, "GET", "/api/search?q="+stamp, "", nil)
	if status != http.StatusOK {
		t.Fatalf("搜索失败: %d", status)
	}
	items := list(res, "items")
	if len(items) < 2 {
		t.Fatalf("FAQ 与文章都应被搜到，实际 %d 条: %v", len(items), res)
	}
	counts := obj(res, "counts")
	if number(counts["doc"]) < 1 || number(counts["article"]) < 1 {
		t.Fatalf("counts 应含 doc/article 计数: %v", counts)
	}

	// 指定 kind=doc 只回问答。
	status, only := s.do(t, "GET", "/api/search?q="+stamp+"&kind=doc", "", nil)
	if status != http.StatusOK {
		t.Fatalf("按 kind 搜索失败: %d", status)
	}
	for _, raw := range list(only, "items") {
		if raw.(map[string]any)["kind"] != "doc" {
			t.Fatalf("kind=doc 过滤失效: %v", raw)
		}
	}
}
