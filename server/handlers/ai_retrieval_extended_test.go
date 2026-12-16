package handlers_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"folio/server/config"
	"folio/server/models"
)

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
	readerToken, readerID := s.register(t, "ai2reader")
	legacyRow(t, s, &models.ExternalWork{Title: "独角兽词", Channel: "watch", SourceURL: "https://example.com/old", Visible: true})
	legacyRow(t, s, &models.Document{Kind: models.KindReport, AuthorID: readerID, Title: "独角兽词", Status: models.StatusPublished, Content: "独角兽词"})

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
	if kinds["report"] || kinds["work"] || kinds["collection"] || kinds["media"] {
		t.Fatalf("不应检索到下线来源，实际: %v", answer["sources"])
	}
	if !kinds["project"] {
		t.Fatalf("应检索到项目来源，实际: %v", answer["sources"])
	}
	if seen == "" || !strings.Contains(seen, "独角兽") {
		t.Fatalf("上游上下文应包含命中内容: %s", seen)
	}
}
