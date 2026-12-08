package handlers_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"folio/server/config"
)

// 本地推理服务（Ollama）不需要 API Key 也能提问：请求应发到本机端点，且不带畸形鉴权头。
func TestAIAskLocalProviderWithoutKey(t *testing.T) {
	var seenAuth string
	var sawBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth = r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		sawBody = string(raw)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"本地模型回答。"}}]}`))
	}))
	defer srv.Close()

	s := newTestAPI(t, func(cfg *config.Config) { cfg.OllamaBaseURL = srv.URL })
	token, _ := s.register(t, "localkey")

	// strict 模式在「站内无资料」时直接返回提示、不调模型；先放一篇可检索内容。
	if status, created := s.do(t, "POST", "/api/docs", token, map[string]any{
		"kind": "article", "title": "本地模型问答", "content": "这篇内容讲本地推理模型怎么接入问答。", "status": "published",
	}); status != http.StatusCreated {
		t.Fatalf("建资料失败: %d %v", status, created)
	}

	status, data := s.do(t, "POST", "/api/ai/ask", token, map[string]string{
		"question": "本地模型怎么用", "provider": "ollama", "model": "qwen3:8b",
	})
	if status != http.StatusOK {
		t.Fatalf("本地服务商免 Key 应可提问: %d %v", status, data)
	}
	if data["provider"] != "ollama" {
		t.Fatalf("应使用 ollama，实际 %v", data["provider"])
	}
	if seenAuth != "" {
		t.Fatalf("本地免 Key 请求不应带 Authorization 头，实际 %q", seenAuth)
	}
	if !strings.Contains(sawBody, "qwen3:8b") {
		t.Fatalf("请求体应包含所选模型: %s", sawBody)
	}
}
