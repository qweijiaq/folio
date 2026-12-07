package handlers_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"folio/server/config"
)

// AI 问答语料要覆盖「非文章」资源：媒体、项目、外链作品。
// 早期只查 documents，用户问「有没有某个视频/项目」时 AI 答没有。
func TestAICoversNonDocumentResources(t *testing.T) {
	seen := ""
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		seen = string(body)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":"msg","type":"message","role":"assistant","model":"m","content":[{"type":"text","text":"已找到相关资料。"}],"stop_reason":"end_turn","usage":{"input_tokens":5,"output_tokens":5}}`)
	}))
	defer fake.Close()

	s := newTestAPI(t, func(cfg *config.Config) { cfg.AIBaseURL = fake.URL })
	rootToken, _ := s.register(t, "ai2root")
	adminToken := s.promoteAdmin(t, rootToken, "ai2staff")
	readerToken, _ := s.register(t, "ai2reader")

	// 外链作品（标签与标题都含检索词）
	if st, _ := s.do(t, "POST", "/api/admin/works", adminToken, map[string]any{
		"channel": "watch", "title": "深空探测精读独角兽词",
		"sourceURL": "https://cdn.example.com/report/1/index.html",
		"tags":      []string{"独角兽词"},
	}); st != http.StatusCreated {
		t.Fatalf("建作品失败: %d", st)
	}
	// 项目
	if st, _ := s.do(t, "POST", "/api/admin/projects", adminToken, map[string]any{
		"title": "独角兽项目", "summary": "一个独角兽词项目", "url": "https://example.com",
	}); st != http.StatusCreated {
		t.Fatalf("建项目失败: %d", st)
	}

	status, answer := s.do(t, "POST", "/api/ai/ask", readerToken, map[string]any{
		"question": "站里有关于独角兽词的内容吗", "apiKey": "user-secret-key", "model": "claude-sonnet-5-5", "mode": "expanded",
	})
	if status != http.StatusOK {
		t.Fatalf("问答失败: %d %v", status, answer)
	}
	kinds := map[string]bool{}
	for _, item := range list(answer, "sources") {
		kinds[item.(map[string]any)["kind"].(string)] = true
	}
	if !kinds["work"] {
		t.Fatalf("应检索到外链作品来源，实际: %v", answer["sources"])
	}
	if !kinds["project"] {
		t.Fatalf("应检索到项目来源，实际: %v", answer["sources"])
	}
	if seen == "" || !strings.Contains(seen, "独角兽") {
		t.Fatalf("上游上下文应包含命中内容: %s", seen)
	}
}
