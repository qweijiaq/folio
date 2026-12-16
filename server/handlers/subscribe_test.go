package handlers_test

import (
	"folio/server/db"
	"folio/server/models"
	"testing"
	"time"
)

func legacyRequest(t *testing.T, s *testAPI, id, reader uint) uint {
	t.Helper()
	var doc models.Document
	if err := s.api.DB.First(&doc, id).Error; err != nil {
		t.Fatal(err)
	}
	r := models.DocAccessRequest{DocID: id, RequesterID: reader, OwnerID: doc.AuthorID, Status: models.AccessPending}
	legacyRow(t, s, &r)
	return r.ID
}
func legacyFAQ(t *testing.T, s *testAPI, author uint, title, content, status string, tags ...string) uint {
	t.Helper()
	d := models.Document{Kind: "faq", Title: title, Content: content, AuthorID: author, Status: status, Tags: tags}
	if status == models.StatusPublished {
		now := time.Now()
		d.PublishedAt = &now
	}
	legacyRow(t, s, &d)
	if err := db.MigrateFAQ(s.api.DB); err != nil {
		t.Fatal(err)
	}
	return d.ID
}
func TestRetiredEndpointsAndLegacySubscription(t *testing.T) {
	s := newTestAPI(t)
	token, id := s.register(t, "archiveadmin")
	row := models.Subscriber{Email: "fan@example.com", Token: "old-link", Active: true}
	legacyRow(t, s, &row)
	for _, r := range [][2]string{{"POST", "/api/subscribe"}, {"GET", "/api/subscribe/confirm?token=old-link"}, {"GET", "/api/timeline"}, {"POST", "/api/ai/translate"}, {"POST", "/api/docs/1/access-requests"}} {
		code, _, _ := s.raw(t, r[0], r[1], token)
		if code != 404 {
			t.Errorf("%s 返回 %d", r[1], code)
		}
	}
	for i := 0; i < 2; i++ {
		code, _, _ := s.raw(t, "GET", "/api/subscribe/unsubscribe?token=old-link", "")
		var saved models.Subscriber
		if err := s.api.DB.First(&saved, row.ID).Error; err != nil || saved.Active || code != 302 {
			t.Fatalf("旧链接退订失败 %d %v", code, err)
		}
	}
	body := map[string]any{"kind": "faq", "title": "旧问答", "content": "新答案", "status": "published"}
	if code, _ := s.do(t, "POST", "/api/docs", token, body); code != 400 {
		t.Fatalf("新建问答 %d", code)
	}
	faq := legacyFAQ(t, s, id, "旧问答", "旧答案", "published")
	body["kind"] = "doc"
	if code, _ := s.do(t, "PUT", "/api/docs/"+itoa(faq), token, body); code != 200 {
		t.Fatalf("更新旧问答 %d", code)
	}
}

func TestFAQMigrationKeepsAccessAndReferences(t *testing.T) {
	s := newTestAPI(t)
	owner, uid := s.register(t, "faqowner")
	reader, rid := s.register(t, "faqreader")
	d := models.Document{Kind: "faq", AuthorID: uid, Title: "secretfaq", Content: "answer", Private: true, Status: "published", SearchHidden: true}
	legacyRow(t, s, &d)
	note := models.Notification{UserID: rid, ActorID: uid, DocKind: "faq", DocID: &d.ID}
	legacyRow(t, s, &note)
	for i := 0; i < 2; i++ {
		if err := db.MigrateFAQ(s.api.DB); err != nil {
			t.Fatal(err)
		}
	}
	var migrated models.Document
	if err := s.api.DB.First(&migrated, d.ID).Error; err != nil || migrated.Kind != "doc" || !migrated.Private || !migrated.SearchHidden || migrated.Content != "answer" || !migrated.UpdatedAt.Equal(d.UpdatedAt) {
		t.Fatalf("迁移失败 %v %+v", err, migrated)
	}
	if err := s.api.DB.First(&note, note.ID).Error; err != nil || note.DocKind != "doc" || *note.DocID != d.ID {
		t.Fatal("通知链接失效")
	}
	path := "/api/docs/" + itoa(d.ID)
	if code, _ := s.do(t, "GET", path, owner, nil); code != 200 {
		t.Fatal(code)
	}
	if code, _ := s.do(t, "GET", path, reader, nil); code != 403 && code != 404 {
		t.Fatal(code)
	}
}
