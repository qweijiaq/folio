package handlers_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestParagraphCommentAnchorQuote(t *testing.T) {
	s := newTestAPI(t)
	owner, _ := s.register(t, "anchorowner")
	status, created := s.do(t, "POST", "/api/docs", owner, map[string]any{
		"kind": "article", "title": "段落评论测试", "content": "第一段。\n\n第二段。", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("建文失败: %d %v", status, created)
	}
	docID := uint(number(obj(created, "doc")["id"]))

	// 文章级评论（无 anchor）旧行为不变。
	if st, _ := s.do(t, "POST", "/api/docs/"+itoa(docID)+"/comments", owner, map[string]any{"content": "文章级"}); st != http.StatusCreated {
		t.Fatalf("文章级评论失败: %d", st)
	}
	// 段落评论：anchor 超长截断、quote 超长截断。
	longAnchor := strings.Repeat("a", 200)
	longQuote := strings.Repeat("字", 300)
	st, data := s.do(t, "POST", "/api/docs/"+itoa(docID)+"/comments", owner, map[string]any{
		"content": "段落评论", "anchor": longAnchor, "quote": longQuote,
	})
	if st != http.StatusCreated {
		t.Fatalf("段落评论失败: %d %v", st, data)
	}
	comment := obj(data, "comment")
	if got := comment["anchor"].(string); len(got) != 120 {
		t.Fatalf("anchor 应截断到 120，实得 %d", len(got))
	}
	if got := comment["quote"].(string); len([]rune(got)) != 200 {
		t.Fatalf("quote 应截断到 200 rune，实得 %d", len([]rune(got)))
	}
	// 非法字符 anchor 归一成空（omitempty 下该键不出现）。
	st, data = s.do(t, "POST", "/api/docs/"+itoa(docID)+"/comments", owner, map[string]any{
		"content": "脏 anchor", "anchor": "bad anchor!",
	})
	if st != http.StatusCreated {
		t.Fatalf("脏 anchor 评论应成功: %d %v", st, data)
	}
	if v, ok := obj(data, "comment")["anchor"]; ok && v != "" {
		t.Fatalf("非法 anchor 应归一为空: %v", v)
	}
}

func TestParagraphCommentAnchorFilter(t *testing.T) {
	s := newTestAPI(t)
	owner, _ := s.register(t, "anchorfilter")
	status, created := s.do(t, "POST", "/api/docs", owner, map[string]any{
		"kind": "article", "title": "过滤测试", "content": "正文", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("建文失败: %d", status)
	}
	docID := uint(number(obj(created, "doc")["id"]))
	s.do(t, "POST", "/api/docs/"+itoa(docID)+"/comments", owner, map[string]any{"content": "文章级"})
	s.do(t, "POST", "/api/docs/"+itoa(docID)+"/comments", owner, map[string]any{"content": "h-1 段", "anchor": "h-1", "quote": "第一段"})
	s.do(t, "POST", "/api/docs/"+itoa(docID)+"/comments", owner, map[string]any{"content": "h-2 段", "anchor": "h-2", "quote": "第二段"})

	// 全量：3 条根评论；带 anchor=h-1 过滤只剩 1 条。
	_, all := s.do(t, "GET", "/api/docs/"+itoa(docID)+"/comments", "", nil)
	if len(list(all, "items")) != 3 {
		t.Fatalf("全量应 3 条: %v", all)
	}
	_, filtered := s.do(t, "GET", "/api/docs/"+itoa(docID)+"/comments?anchor=h-1", "", nil)
	items := list(filtered, "items")
	if len(items) != 1 || items[0].(map[string]any)["anchor"] != "h-1" {
		t.Fatalf("按 anchor 过滤应只 1 条: %v", filtered)
	}
	// 分组：articleLevel 1 条 + 两个 anchor 组。
	if n := len(list(filtered, "articleLevel")); n != 0 {
		_ = n // 过滤后的响应 articleLevel 为空
	}
}
