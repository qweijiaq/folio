package handlers_test

import (
	"folio/server/models"
	"net/http"
	"testing"
)

func TestLegacyCommentQuote(t *testing.T) {
	s := newTestAPI(t)
	owner, uid := s.register(t, "anchorowner")
	status, created := s.do(t, "POST", "/api/docs", owner, map[string]any{
		"kind": "article", "title": "段落评论测试", "content": "第一段。\n\n第二段。", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("建文失败: %d %v", status, created)
	}
	docID := uint(number(obj(created, "doc")["id"]))

	legacyRow(t, s, &models.Comment{DocID: docID, UserID: uid, Content: "旧评", Anchor: "h1", Quote: "第一段"})
	path := "/api/docs/" + itoa(docID) + "/comments"
	if st, _ := s.do(t, "POST", path, owner, map[string]any{"content": "新评", "anchor": "h2", "quote": "第二段"}); st != 201 {
		t.Fatal(st)
	}
	st, data := s.do(t, "GET", path+"?anchor=h1", owner, nil)
	items := list(data, "items")
	if st != 200 || len(items) != 2 || data["anchors"] != nil || items[0].(map[string]any)["quote"] != nil || items[1].(map[string]any)["quote"] != "第一段" {
		t.Fatalf("comments: %d %v", st, data)
	}
}
