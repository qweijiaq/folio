package handlers_test

import (
	"net/http"
	"strings"
	"testing"
)

// TestSearchRateLimitAndKeywordCap 锁定 §C3：搜索按 IP 限流（10 次/分钟），
// 关键词长度上限 64 rune，超限直接 400 而不是把超长 LIKE 打进 DB。
func TestSearchRateLimitAndKeywordCap(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "root")
	adminToken := s.promoteAdmin(t, ownerToken, "writer")
	status, created := s.do(t, "POST", "/api/docs", adminToken, map[string]any{
		"kind": "article", "title": "限流测试文章", "content": "正文内容", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建文章失败: %d %v", status, created)
	}

	// 超长关键词：400，且不消耗限流配额。
	long := strings.Repeat("搜", 65)
	if status, data := s.do(t, "GET", "/api/search?q="+long, "", nil); status != http.StatusBadRequest {
		t.Fatalf("65 字关键词应 400，实际 %d %v", status, data)
	}
	// 恰好 64 字放行（边界）。
	edge := strings.Repeat("搜", 64)
	if status, _ := s.do(t, "GET", "/api/search?q="+edge, "", nil); status == http.StatusBadRequest {
		t.Fatalf("64 字关键词应放行，实际 %d", status)
	}

	// 限流：同一 IP 10 次/分钟。上面的边界请求已用掉 1 次，所以还能再跑 9 次 200，
	// 之后转 429。这里循环试探直到出现 429，并断言它出现在第 10 次之后。
	okCount := 1
	sawTooMany := false
	for i := 0; i < 15; i++ {
		status, _ := s.do(t, "GET", "/api/search?q=%E6%AD%A3%E6%96%87", "", nil) // q=正文
		if status == http.StatusTooManyRequests {
			sawTooMany = true
			if okCount != 10 {
				t.Fatalf("限流应在第 10 次之后触发，实际放行了 %d 次", okCount)
			}
			break
		}
		if status != http.StatusOK {
			t.Fatalf("搜索应 200，实际 %d", status)
		}
		okCount++
	}
	if !sawTooMany {
		t.Fatalf("连续搜索应触发 429 限流，实际放行 %d 次仍未限流", okCount)
	}

	// 空关键词的空态请求不打 DB，也不该被限流拦住（限流只算真检索）。
	if status, _ := s.do(t, "GET", "/api/search?q=", "", nil); status != http.StatusOK {
		t.Fatalf("空关键词空态请求应 200，实际 %d", status)
	}
}
