package handlers_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"folio/server/config"
)

// 无用户 Key 时导航/代码讲解都应 503，绝不使用站点 Key。
func TestAINavigateNoKey(t *testing.T) {
	s := newTestAPI(t, func(cfg *config.Config) { cfg.AIAPIKey = "site-key" })
	token, _ := s.register(t, "navnokey")
	status, _ := s.do(t, "POST", "/api/ai/navigate", token, map[string]string{"query": "缓存怎么做"})
	if status != http.StatusServiceUnavailable {
		t.Fatalf("无用户 Key 应 503，实得 %d", status)
	}
}

func TestAINavigateTooLong(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "navlong")
	long := ""
	for i := 0; i < 210; i++ {
		long += "字"
	}
	status, _ := s.do(t, "POST", "/api/ai/navigate", token, map[string]string{"query": long})
	if status != http.StatusBadRequest {
		t.Fatalf("超长 query 应 400，实得 %d", status)
	}
}

// 保存用户 Key 后，导航接口应只保留候选里真实存在的 id（伪造 id 丢弃）。
func TestAINavigateFiltersFakeIDs(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		// 模型编造 id=9999，并正确挑一个候选（实际 id 由测试注入不了，这里只验证过滤逻辑：
		// 9999 必被丢弃；其余项保持结构）。
		fmt.Fprint(w, `{"id":"msg","type":"message","role":"assistant","model":"claude-sonnet-5-5","content":[{"type":"text","text":"{\"picks\":[{\"id\":9999,\"reason\":\"编造\"}],\"answer\":\"看看这些\"}"}],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`)
	}))
	defer fake.Close()

	s := newTestAPI(t, func(cfg *config.Config) { cfg.AIBaseURL = fake.URL })
	owner, _ := s.register(t, "navowner")
	s.do(t, "POST", "/api/docs", owner, map[string]any{
		"kind": "article", "title": "缓存失效策略", "content": "这篇讲缓存怎么做与失效。", "status": "published",
	})
	// 保存用户 anthropic key。
	status, _ := s.do(t, "PUT", "/api/ai/keys", owner, map[string]string{"provider": "anthropic", "apiKey": "sk-user-secret-key"})
	if status != http.StatusOK {
		t.Fatalf("保存 Key 失败: %d", status)
	}
	status, data := s.do(t, "POST", "/api/ai/navigate", owner, map[string]string{"query": "缓存"})
	if status != http.StatusOK {
		t.Fatalf("导航应 200: %d %v", status, data)
	}
	if len(list(data, "picks")) != 0 {
		t.Fatalf("编造的 id 应被全部丢弃: %v", data["picks"])
	}
}

func TestAIExplainCodeTooLong(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "codelong")
	long := ""
	for i := 0; i < 8005; i++ {
		long += "x"
	}
	status, _ := s.do(t, "POST", "/api/ai/explain-code", token, map[string]string{"code": long, "language": "go"})
	if status != http.StatusBadRequest {
		t.Fatalf("超长代码应 400，实得 %d", status)
	}
}
