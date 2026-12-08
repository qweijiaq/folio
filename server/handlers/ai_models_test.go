package handlers_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"folio/server/config"
)

func TestAIListModelsOpenAICompatible(t *testing.T) {
	var seenAuth, seenPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth = r.Header.Get("Authorization")
		seenPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"model-b"},{"id":"model-a"},{"id":"model-a"}]}`))
	}))
	defer srv.Close()

	s := newTestAPI(t, func(cfg *config.Config) { cfg.DeepSeekBaseURL = srv.URL })
	token, _ := s.register(t, "modelslist")

	status, data := s.do(t, "GET", "/api/ai/models?provider=deepseek&apiKey=user-secret-key", token, nil)
	if status != http.StatusOK {
		t.Fatalf("拉取模型列表失败: %d %v", status, data)
	}
	if data["error"] != nil && data["error"] != "" {
		t.Fatalf("不应有错误: %v", data)
	}
	raw, _ := json.Marshal(data["models"])
	var models []string
	_ = json.Unmarshal(raw, &models)
	// 去重 + 排序：model-a 在前且只出现一次。
	want := []string{"model-a", "model-b"}
	if strings.Join(models, ",") != strings.Join(want, ",") {
		t.Fatalf("模型列表应去重排序为 %v，实际 %v", want, models)
	}
	if seenPath != "/models" {
		t.Fatalf("应请求 {base}/models，实际路径 %q", seenPath)
	}
	if seenAuth != "Bearer user-secret-key" {
		t.Fatalf("应带用户 Key，实际 Authorization=%q", seenAuth)
	}
}

func TestAIListModelsAnthropicUsesV1Models(t *testing.T) {
	var seenPath, seenKey, seenVersion string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPath = r.URL.Path
		seenKey = r.Header.Get("x-api-key")
		seenVersion = r.Header.Get("anthropic-version")
		_, _ = w.Write([]byte(`{"data":[{"id":"claude-sonnet-5-5"}]}`))
	}))
	defer srv.Close()

	s := newTestAPI(t, func(cfg *config.Config) { cfg.AIBaseURL = srv.URL })
	token, _ := s.register(t, "modelsanthropic")

	status, data := s.do(t, "GET", "/api/ai/models?provider=anthropic&apiKey=sk-ant-user-key", token, nil)
	if status != http.StatusOK {
		t.Fatalf("拉取失败: %d %v", status, data)
	}
	if seenPath != "/v1/models" {
		t.Fatalf("Anthropic 应请求 /v1/models，实际 %q", seenPath)
	}
	if seenKey != "sk-ant-user-key" {
		t.Fatalf("应带 x-api-key，实际 %q", seenKey)
	}
	if seenVersion == "" {
		t.Fatal("Anthropic 请求缺少 anthropic-version 头")
	}
}

func TestAIListModelsNoKeyReturnsHint(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "modelsnokey")
	status, data := s.do(t, "GET", "/api/ai/models?provider=openai", token, nil)
	if status != http.StatusOK {
		t.Fatalf("缺 Key 应是可读提示而非 5xx: %d %v", status, data)
	}
	if msg, _ := data["error"].(string); !strings.Contains(msg, "API Key") {
		t.Fatalf("缺 Key 时应提示配置 Key，实际 %v", data)
	}
}

func TestAIListModelsGatewayHTMLIsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html>login</html>"))
	}))
	defer srv.Close()

	s := newTestAPI(t, func(cfg *config.Config) { cfg.OpenAIBaseURL = srv.URL })
	token, _ := s.register(t, "modelshtml")
	status, data := s.do(t, "GET", "/api/ai/models?provider=openai&apiKey=sk-user-secret-key", token, nil)
	if status != http.StatusOK {
		t.Fatalf("网关返回非 JSON 应可读报错: %d %v", status, data)
	}
	if msg, _ := data["error"].(string); !strings.Contains(msg, "JSON") {
		t.Fatalf("应提示返回不是合法 JSON，实际 %v", data)
	}
}

func TestAIListModelsRejectsUnknownProvider(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "modelsunknown")
	status, _ := s.do(t, "GET", "/api/ai/models?provider=nope", token, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("未知服务商应 400，实际 %d", status)
	}
}
