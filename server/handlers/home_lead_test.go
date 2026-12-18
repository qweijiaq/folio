package handlers_test

import (
	"folio/server/models"
	"testing"
)

func TestIndependentHomeLead(t *testing.T) {
	s := newTestAPI(t)
	token, owner := s.register(t, "homelead")
	create := func(kind, status string, pinned bool) uint {
		t.Helper()
		d := models.Document{Title: "示例", Tags: []string{}, AuthorID: owner, Kind: kind, Status: status, Pinned: pinned}
		if err := s.api.DB.Create(&d).Error; err != nil {
			t.Fatal(err)
		}
		return d.ID
	}
	choose := func(id uint, want int) {
		t.Helper()
		code, body := s.do(t, "PUT", "/api/admin/settings", token, map[string]any{"homeLeadID": id})
		if code != want {
			t.Fatalf("设置头条 %d: %d %v", id, code, body)
		}
	}
	check := func(id uint) {
		t.Helper()
		code, body := s.do(t, "GET", "/api/site", "", nil)
		if code != 200 || uint(number(obj(body, "featured")["id"])) != id {
			t.Fatalf("首页头条应为 %d，实际 %v", id, body["featured"])
		}
		code, body = s.do(t, "GET", "/api/docs?kind=article&sort=home&pageSize=5", "", nil)
		items := list(body, "items")
		if code != 200 || len(items) != 5 || uint(number(items[0].(map[string]any)["id"])) != id {
			t.Fatalf("站内返回首页应以 %d 开头", id)
		}
	}
	lead := create(models.KindArticle, models.StatusPublished, false)
	var newest uint
	for i := 0; i < 6; i++ {
		newest = create(models.KindArticle, models.StatusPublished, true)
	}
	check(newest)
	choose(lead, 200)
	check(lead)
	choose(create(models.KindDoc, models.StatusPublished, false), 400)
	choose(create(models.KindArticle, models.StatusDraft, false), 400)
	check(lead)
	code, _ := s.do(t, "DELETE", "/api/docs/"+itoa(lead), token, nil)
	if code != 200 {
		t.Fatalf("删除头条失败: %d", code)
	}
	check(newest)
}
