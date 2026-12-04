package handlers_test

import (
	"net/http"
	"testing"
)

func TestCollectionsFlow(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, ownerID := s.register(t, "root")
	adminToken := s.promoteAdmin(t, ownerToken, "writer")
	readerToken, readerID := s.register(t, "reader")

	// 建一篇公开文章供引用。
	_, docCreated := s.do(t, "POST", "/api/docs", adminToken, map[string]any{
		"kind": "article", "title": "被策展的文章", "content": "正文", "status": "published",
	})
	docID := uint(number(obj(docCreated, "doc")["id"]))

	// 普通用户不能设 official。
	status, _ := s.do(t, "POST", "/api/collections", readerToken, map[string]any{
		"title": "冒充官方", "official": true,
	})
	if status != http.StatusForbidden {
		t.Fatalf("普通用户设 official 应 403，实际 %d", status)
	}

	// 普通用户建私有合集，引用一篇文章。
	status, created := s.do(t, "POST", "/api/collections", readerToken, map[string]any{
		"title": "我的收藏", "visibility": "private",
		"items": []map[string]any{{"kind": "article", "id": docID, "note": "很好看"}},
	})
	if status != http.StatusCreated {
		t.Fatalf("创建合集失败: %d %v", status, created)
	}
	colID := uint(number(obj(created, "collection")["id"]))

	// 私有合集公众不可见。
	if _, pub := s.do(t, "GET", "/api/collections", "", nil); len(list(pub, "items")) != 0 {
		t.Fatalf("私有合集不应出现在公开列表")
	}
	if status, _ := s.do(t, "GET", "/api/collections/"+itoa(colID), ownerToken, nil); status != http.StatusOK {
		// ownerToken 是超管，应可见任意私有合集
		t.Fatalf("管理员应可见私有合集，实际 %d", status)
	}

	// 他人（非作者非管理员）查看私有合集应 404。
	if status, _ := s.do(t, "GET", "/api/collections/"+itoa(colID), readerToken, nil); status != http.StatusOK {
		// 读者就是作者本人，应能看自己的私有合集
		t.Fatalf("作者应能看自己的合集，实际 %d", status)
	}
	otherToken, _ := s.register(t, "other")
	if status, _ := s.do(t, "GET", "/api/collections/"+itoa(colID), otherToken, nil); status != http.StatusNotFound {
		t.Fatalf("他人查看私有合集应 404，实际 %d", status)
	}

	// 他人改私有合集应 403。
	if status, _ := s.do(t, "PUT", "/api/collections/"+itoa(colID), otherToken, map[string]any{"title": "篡改"}); status != http.StatusForbidden {
		t.Fatalf("他人改合集应 403，实际 %d", status)
	}

	// 管理员建官方公开合集，详情批量解析条目。
	status, official := s.do(t, "POST", "/api/collections", adminToken, map[string]any{
		"title": "官方精选", "official": true, "visibility": "public",
		"items": []map[string]any{
			{"kind": "article", "id": docID, "note": "必读"},
			{"kind": "article", "id": 99999}, // 不存在，应被跳过
		},
	})
	if status != http.StatusCreated {
		t.Fatalf("建官方合集失败: %d", status)
	}
	officialID := uint(number(obj(official, "collection")["id"]))

	_, detail := s.do(t, "GET", "/api/collections/"+itoa(officialID), "", nil)
	col := obj(detail, "collection")
	items, _ := col["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("详情应解析出 1 条有效条目（不存在条目跳过），实际 %d", len(items))
	}
	first, _ := items[0].(map[string]any)
	if first["title"] != "被策展的文章" || first["url"] != "/articles/"+itoa(docID) {
		t.Fatalf("条目解析异常: %v", first)
	}

	// 公开列表应包含官方合集。
	_, pub := s.do(t, "GET", "/api/collections", "", nil)
	if len(list(pub, "items")) != 1 {
		t.Fatalf("公开列表应含 1 个公开合集，实际 %d", len(list(pub, "items")))
	}
	_ = ownerID
	_ = readerID
}
