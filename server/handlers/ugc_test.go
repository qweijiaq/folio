package handlers_test

import (
	"net/http"
	"testing"
)

func TestShoutModerationFlow(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "root")
	adminToken := s.promoteAdmin(t, ownerToken, "writer")
	readerToken, _ := s.register(t, "reader")

	// 读者提交留言 → pending，公众列表看不到。
	status, created := s.do(t, "POST", "/api/shouts", readerToken, map[string]any{"content": "你好，这个站很棒"})
	if status != http.StatusCreated {
		t.Fatalf("提交留言失败: %d %v", status, created)
	}
	if created["pending"] != true {
		t.Fatalf("新留言应 pending，实际 %v", created)
	}
	shoutID := uint(number(obj(created, "shout")["id"]))

	if _, listRes := s.do(t, "GET", "/api/shouts", "", nil); len(list(listRes, "items")) != 0 {
		t.Fatalf("pending 留言不应公开可见")
	}

	// 非管理员审核应 403。
	if status, _ := s.do(t, "POST", "/api/admin/moderation/shouts/"+itoa(shoutID)+"/approve", readerToken, nil); status != http.StatusForbidden {
		t.Fatalf("非管理员审核应 403，实际 %d", status)
	}

	// 管理员通过 → 公开可见。
	if status, _ := s.do(t, "POST", "/api/admin/moderation/shouts/"+itoa(shoutID)+"/approve", adminToken, nil); status != http.StatusOK {
		t.Fatalf("管理员审核失败: %d", status)
	}
	_, listRes := s.do(t, "GET", "/api/shouts", "", nil)
	items := list(listRes, "items")
	if len(items) != 1 || items[0].(map[string]any)["content"] != "你好，这个站很棒" {
		t.Fatalf("通过后留言应公开且内容纯文本，实际 %v", items)
	}
}

func TestQuestionAnonymousAndFlow(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "root")
	adminToken := s.promoteAdmin(t, ownerToken, "writer")
	askerToken, askerID := s.register(t, "asker")

	status, created := s.do(t, "POST", "/api/questions", askerToken, map[string]any{"content": "你怎么看自托管？", "anonymous": true})
	if status != http.StatusCreated {
		t.Fatalf("提交提问失败: %d %v", status, created)
	}
	qid := uint(number(obj(created, "question")["id"]))

	// 未回答：公众不可见。
	if _, pub := s.do(t, "GET", "/api/questions", "", nil); len(list(pub, "items")) != 0 {
		t.Fatalf("未回答提问不应公开")
	}

	// 管理员回答并公开。
	status, _ = s.do(t, "POST", "/api/admin/moderation/questions/"+itoa(qid)+"/answer", adminToken, map[string]any{
		"answer": "因为想完全掌控数据。", "public": true,
	})
	if status != http.StatusOK {
		t.Fatalf("回答提问失败: %d", status)
	}

	_, pub := s.do(t, "GET", "/api/questions", "", nil)
	items := list(pub, "items")
	if len(items) != 1 {
		t.Fatalf("回答后应公开 1 条，实际 %d", len(items))
	}
	row := items[0].(map[string]any)
	if row["anonymous"] != true {
		t.Fatalf("应标记 anonymous")
	}
	if row["user"] != nil {
		t.Fatalf("匿名提问对公众 user 应为 null，实际 %v", row["user"])
	}

	// 管理员视角可见 userID（落库用于防刷），但公开接口不暴露。
	_, adminList := s.do(t, "GET", "/api/admin/moderation/questions?status=answered", adminToken, nil)
	adminItems := list(adminList, "items")
	if len(adminItems) != 1 {
		t.Fatalf("管理端应能看全部提问，实际 %d", len(adminItems))
	}
	if u, ok := adminItems[0].(map[string]any)["user"].(map[string]any); !ok || uint(number(u["id"])) != askerID {
		t.Fatalf("管理端应可见匿名提问的真实用户，实际 %v", adminItems[0])
	}
}

func TestErratumFlow(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "root")
	adminToken := s.promoteAdmin(t, ownerToken, "writer")
	readerToken, _ := s.register(t, "reader2")

	// 先建一篇已发布文章。
	status, created := s.do(t, "POST", "/api/docs", adminToken, map[string]any{
		"kind": "article", "title": "有错的文章", "content": "正文", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("建文章失败: %d", status)
	}
	docID := uint(number(obj(created, "doc")["id"]))

	// 读者报告错误。
	status, rep := s.do(t, "POST", "/api/errata", readerToken, map[string]any{
		"documentID": docID, "excerpt": "选中片段", "content": "这里数据错了",
	})
	if status != http.StatusCreated {
		t.Fatalf("报告勘误失败: %d %v", status, rep)
	}
	eid := uint(number(obj(rep, "erratum")["id"]))

	// open 记录对公众不可见。
	_, pub := s.do(t, "GET", "/api/errata?documentID="+itoa(docID), "", nil)
	if len(list(pub, "items")) != 0 {
		t.Fatalf("open 勘误公众不可见")
	}

	// 非管理员 fix 应 403。
	if status, _ := s.do(t, "POST", "/api/admin/moderation/errata/"+itoa(eid)+"/fix", readerToken, nil); status != http.StatusForbidden {
		t.Fatalf("非管理员 fix 应 403，实际 %d", status)
	}

	// 管理员标记 fixed → 公开可见，且不含报告人身份。
	status, _ = s.do(t, "POST", "/api/admin/moderation/errata/"+itoa(eid)+"/fix", adminToken, nil)
	if status != http.StatusOK {
		t.Fatalf("fix 失败: %d", status)
	}
	_, pub2 := s.do(t, "GET", "/api/errata?documentID="+itoa(docID), "", nil)
	items := list(pub2, "items")
	if len(items) != 1 {
		t.Fatalf("fixed 后应公开 1 条，实际 %d", len(items))
	}
	row := items[0].(map[string]any)
	if row["status"] != "fixed" {
		t.Fatalf("状态应为 fixed，实际 %v", row["status"])
	}
	if _, ok := row["user"]; ok {
		t.Fatalf("勘误不应暴露报告人身份")
	}
}
