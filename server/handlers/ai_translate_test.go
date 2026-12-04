package handlers_test

import (
	"net/http"
	"testing"
)

// TestAITranslateValidation 验证翻译端点的入参校验（在触达上游 provider 之前返回 400）。
// 不真实调用模型：只测非法语言、空文本、超长文本、未登录。
func TestAITranslateValidation(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "root")

	// 未登录应 401。
	if status, _ := s.do(t, "POST", "/api/ai/translate", "", map[string]any{"text": "hi", "targetLang": "en"}); status != http.StatusUnauthorized {
		t.Fatalf("未登录翻译应 401，实际 %d", status)
	}

	// 非法目标语言 400。
	if status, _ := s.do(t, "POST", "/api/ai/translate", ownerToken, map[string]any{"text": "hi", "targetLang": "fr"}); status != http.StatusBadRequest {
		t.Fatalf("非法语言应 400，实际 %d", status)
	}

	// 空文本 400。
	if status, _ := s.do(t, "POST", "/api/ai/translate", ownerToken, map[string]any{"text": "  ", "targetLang": "en"}); status != http.StatusBadRequest {
		t.Fatalf("空文本应 400，实际 %d", status)
	}

	// 超长文本（>2000 字）400。
	long := make([]rune, 2100)
	for i := range long {
		long[i] = '字'
	}
	if status, _ := s.do(t, "POST", "/api/ai/translate", ownerToken, map[string]any{"text": string(long), "targetLang": "en"}); status != http.StatusBadRequest {
		t.Fatalf("超长文本应 400，实际 %d", status)
	}

	// 缺少 API Key（未配置、无存储 Key）应 400 而不是 500。
	if status, _ := s.do(t, "POST", "/api/ai/translate", ownerToken, map[string]any{
		"text": "hello", "targetLang": "en", "provider": "deepseek",
	}); status != http.StatusBadRequest {
		t.Fatalf("缺 Key 应 400，实际 %d", status)
	}
}
