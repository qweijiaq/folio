package handlers_test

import (
	"folio/server/models"
	"testing"
)

func TestRetiredFeaturesPreserveHistory(t *testing.T) {
	s := newTestAPI(t)
	token, user := s.register(t, "archiveowner")
	body := map[string]any{"kind": "article", "title": "历史文章", "content": "```run:js\nconsole.log(1)\n```", "status": "published"}
	status, out := s.do(t, "POST", "/api/docs", token, body)
	if status != 201 {
		t.Fatalf("create: %d", status)
	}
	id := uint(number(obj(out, "doc")["id"]))
	db := s.api.DB
	if err := db.Model(&models.Document{}).Where("id = ?", id).Updates(map[string]any{"live_doc": true, "runnable": true, "live_doc_scope": "{}", "runnable_config": "{}"}).Error; err != nil {
		t.Fatal(err)
	}
	notice := models.GlobalNotice{Title: "历史公告", CreatedBy: user}
	legacyRow(t, s, &notice)
	rows := []any{&models.NoticeRead{UserID: user, NoticeID: notice.ID}, &models.Erratum{UserID: user, DocumentID: id, Content: "历史勘误"}, &models.AIFeedback{UserID: user, Question: "旧问题"}}
	for _, row := range rows {
		legacyRow(t, s, row)
	}
	body["liveDoc"] = false
	body["runnable"] = false
	body["title"] = "更新标题"
	status, out = s.do(t, "PUT", "/api/docs/"+itoa(id), token, body)
	if status != 200 {
		t.Fatalf("update: %d %v", status, out)
	}
	status, out = s.do(t, "GET", "/api/docs/"+itoa(id), token, nil)
	doc := obj(out, "doc")
	if status != 200 || doc["title"] != body["title"] || doc["content"] != body["content"] {
		t.Fatal("更新后正文异常")
	}
	for _, key := range []string{"liveDoc", "liveDocScope", "runnable", "runnableConfig"} {
		if _, ok := doc[key]; ok {
			t.Errorf("仍返回 %s", key)
		}
	}
	var saved models.Document
	if err := db.First(&saved, id).Error; err != nil || !saved.LiveDoc || !saved.Runnable || saved.LiveDocScope != "{}" || saved.RunnableConfig != "{}" {
		t.Fatal("历史配置被覆盖", err)
	}
	for _, path := range []string{"/api/inbox", "/api/notifications"} {
		status, out = s.do(t, "GET", path, token, nil)
		if status != 200 || out["notices"] != nil || out["noticeUnread"] != nil {
			t.Errorf("公告残留 %s", path)
		}
	}
	for _, pair := range [][2]string{{"GET", "graph"}, {"GET", "docs/1/timeline"}, {"POST", "ai/navigate"}, {"POST", "ai/explain-code"}, {"POST", "ai/feedback"}, {"GET", "admin/ai-feedback"}, {"GET", "errata"}, {"POST", "errata"}, {"GET", "admin/moderation/errata"}, {"POST", "admin/moderation/errata/1/fix"}, {"GET", "notices"}, {"POST", "notices/read"}, {"GET", "admin/notices"}, {"POST", "admin/notices"}, {"DELETE", "admin/notices/1"}} {
		status, _, _ := s.raw(t, pair[0], "/api/"+pair[1], token)
		if status != 404 {
			t.Errorf("%v: %d", pair, status)
		}
	}
	for _, row := range append(rows, &notice) {
		var count int64
		if err := db.Model(row).Count(&count).Error; err != nil || count != 1 {
			t.Errorf("%T 历史数据异常 %d %v", row, count, err)
		}
	}
}
