package handlers_test

import (
	"net/http"
	"testing"
	"time"

	"folio/server/config"
	"folio/server/handlers"
	"folio/server/models"
)

func TestWeeklyDisabledWithoutSMTP(t *testing.T) {
	s := newTestAPI(t)
	status, data := s.do(t, "POST", "/api/weekly/subscribe", "", map[string]string{"email": "a@example.com"})
	if status != http.StatusServiceUnavailable {
		t.Fatalf("未配置邮件应 503: %d %v", status, data)
	}
}

func TestWeeklySubscribeInvalidEmail(t *testing.T) {
	s := newTestAPI(t, func(cfg *config.Config) { cfg.MailDebug = true })
	status, _ := s.do(t, "POST", "/api/weekly/subscribe", "", map[string]string{"email": "not-an-email"})
	if status != http.StatusBadRequest {
		t.Fatalf("非法邮箱应 400: %d", status)
	}
}

// 重复订阅与首次订阅返回同一成功文案，不泄露邮箱是否存在（防枚举）。
func TestWeeklySubscribeNoEnumeration(t *testing.T) {
	s := newTestAPI(t, func(cfg *config.Config) { cfg.MailDebug = true })
	_, first := s.do(t, "POST", "/api/weekly/subscribe", "", map[string]string{"email": "dup@example.com"})
	status, second := s.do(t, "POST", "/api/weekly/subscribe", "", map[string]string{"email": "dup@example.com"})
	if status != http.StatusOK {
		t.Fatalf("重复订阅应 200: %d", status)
	}
	if first["message"] != second["message"] {
		t.Fatalf("首次与重复订阅文案应一致: %v vs %v", first["message"], second["message"])
	}
}

func TestWeeklyConfirmInvalidToken(t *testing.T) {
	s := newTestAPI(t)
	code, _, _ := s.raw(t, "GET", "/api/weekly/confirm?token=nope", "")
	if code != http.StatusFound {
		t.Fatalf("无效 token 应 302 跳结果页: %d", code)
	}
}

// 周报只选最近 7 天已发布的文章，草稿/旧文不选。
func TestWeeklySelectsPublishedOnly(t *testing.T) {
	s := newTestAPI(t)
	owner, _ := s.register(t, "weeklysel")
	create := func(title, status string, daysAgo int) {
		mk := map[string]any{"kind": "article", "title": title, "content": "正文", "status": status}
		if status == "published" {
			mk["publishAt"] = time.Now().AddDate(0, 0, -daysAgo)
		}
		st, data := s.do(t, "POST", "/api/docs", owner, mk)
		if st != http.StatusCreated {
			t.Fatalf("创建失败 %s: %d %v", title, st, data)
		}
	}
	create("近七天的公开文章", "published", 1)
	create("草稿文章", "draft", 0)

	docs, err := handlers.WeeklyPickForTest(s.api.DB, time.Now(), 5)
	if err != nil {
		t.Fatalf("选取失败: %v", err)
	}
	found := false
	for _, d := range docs {
		if d.Status != models.StatusPublished {
			t.Fatalf("周报不应包含非已发布内容: %s", d.Status)
		}
		if d.Title == "近七天的公开文章" {
			found = true
		}
	}
	if !found {
		t.Fatal("应选中近七天的已发布文章")
	}
}
