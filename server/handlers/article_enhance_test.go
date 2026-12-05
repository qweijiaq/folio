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

// TestDocLiveDocToggle 验证活文档开关：文档也能开（读者在正文里选中即可追问），
// 资源型 kind（问答/书单/报告）即使传了也一律忽略——它们没有正文阅读面。
func TestDocLiveDocToggle(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "root")
	adminToken := s.promoteAdmin(t, ownerToken, "writer")

	status, created := s.do(t, "POST", "/api/docs", adminToken, map[string]any{
		"kind": "doc", "title": "活文档", "content": "正文", "status": "published", "liveDoc": true,
	})
	if status != http.StatusCreated {
		t.Fatalf("建文档失败: %d %v", status, created)
	}
	docID := uint(number(obj(created, "doc")["id"]))
	if obj(created, "doc")["liveDoc"] != true {
		t.Fatalf("文档应能开启活文档，实际 %v", obj(created, "doc")["liveDoc"])
	}

	// 关闭走同一条更新路径。
	if status, _ := s.do(t, "PUT", "/api/docs/"+itoa(docID), adminToken, map[string]any{
		"kind": "doc", "title": "活文档", "content": "正文", "status": "published", "liveDoc": false,
	}); status != http.StatusOK {
		t.Fatalf("更新文档失败: %d", status)
	}
	_, detail := s.do(t, "GET", "/api/docs/"+itoa(docID), adminToken, nil)
	if obj(detail, "doc")["liveDoc"] != false {
		t.Fatalf("关闭后 liveDoc 应为 false，实际 %v", obj(detail, "doc")["liveDoc"])
	}

	// 资源型 kind 不接受该开关。
	for _, kind := range []string{"faq", "reading", "report"} {
		status, out := s.do(t, "POST", "/api/docs", adminToken, map[string]any{
			"kind": kind, "title": "资源 " + kind, "content": "正文", "status": "published", "liveDoc": true,
		})
		if status != http.StatusCreated {
			t.Fatalf("建 %s 失败: %d %v", kind, status, out)
		}
		if obj(out, "doc")["liveDoc"] != false {
			t.Fatalf("%s 不应接受 liveDoc，实际 %v", kind, obj(out, "doc")["liveDoc"])
		}
	}
}
