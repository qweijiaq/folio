package handlers_test

import (
	"net/http"
	"testing"
)

// TestArticleEnhancementFields 验证 D1/D4 字段：article 可写 runnable/liveDoc 与配置；
// 文档 kind 忽略这些字段；非法 JSON 配置被置空而非报错。
func TestArticleEnhancementFields(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "root")
	adminToken := s.promoteAdmin(t, ownerToken, "writer")

	status, created := s.do(t, "POST", "/api/docs", adminToken, map[string]any{
		"kind": "article", "title": "可运行文章", "content": "```run:js\nconsole.log(1)\n```", "status": "published",
		"runnable": true, "runnableConfig": `{"height":200,"timeoutMs":2000}`,
		"liveDoc": true, "liveDocScope": `{"maxChunks":6}`,
	})
	if status != http.StatusCreated {
		t.Fatalf("创建可运行文章失败: %d %v", status, created)
	}
	doc := obj(created, "doc")
	if doc["runnable"] != true || doc["liveDoc"] != true {
		t.Fatalf("runnable/liveDoc 未落库: %v", doc)
	}

	// 非法 JSON 配置应被置空且不报错。
	status, created2 := s.do(t, "POST", "/api/docs", adminToken, map[string]any{
		"kind": "article", "title": "坏配置", "content": "x", "status": "draft",
		"runnableConfig": "{not json",
	})
	if status != http.StatusCreated {
		t.Fatalf("非法配置不应阻止创建: %d", status)
	}
	if obj(created2, "doc")["runnableConfig"] != "" {
		t.Fatalf("非法 JSON 配置应被置空，实际 %v", obj(created2, "doc")["runnableConfig"])
	}

	// 文档 kind 即使传了 runnable 也应被忽略（保持 false）。
	status, docCreated := s.do(t, "POST", "/api/docs", adminToken, map[string]any{
		"kind": "doc", "title": "普通文档", "content": "x", "status": "published", "runnable": true,
	})
	if status != http.StatusCreated {
		t.Fatalf("建文档失败: %d", status)
	}
	if obj(docCreated, "doc")["runnable"] != false {
		t.Fatalf("文档 kind 不应接受 runnable，实际 %v", obj(docCreated, "doc")["runnable"])
	}
}
