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

// subscribe 直接写一条订阅记录并返回 token，绕开 SMTP 依赖来构造确认链路。
func (s *testAPI) weeklySub(t *testing.T, email, token string) models.WeeklySubscription {
	t.Helper()
	sub := models.WeeklySubscription{Email: email, Token: token}
	if err := s.api.DB.Create(&sub).Error; err != nil {
		t.Fatalf("写入周报订阅失败: %v", err)
	}
	return sub
}

// 确认链路是幂等的：重复点邮件里的确认链接都应落到 confirmed 结果页，
// 第二次不能变成 invalid（否则用户会以为订阅没成功）。
func TestWeeklyConfirmIdempotent(t *testing.T) {
	s := newTestAPI(t)
	sub := s.weeklySub(t, "idem@example.com", "idem-token")

	for round := 1; round <= 2; round++ {
		code, headers, _ := s.raw(t, "GET", "/api/weekly/confirm?token=idem-token", "")
		if code != http.StatusFound {
			t.Fatalf("第 %d 次确认应 302，实际 %d", round, code)
		}
		if loc := headers.Get("Location"); loc != "/weekly?status=confirmed" {
			t.Fatalf("第 %d 次确认应跳 confirmed，实际 %q", round, loc)
		}
		var got models.WeeklySubscription
		if err := s.api.DB.First(&got, sub.ID).Error; err != nil {
			t.Fatalf("读取订阅失败: %v", err)
		}
		if !got.Confirmed {
			t.Fatalf("第 %d 次确认后 confirmed 应为 true", round)
		}
	}
}

// 退订后 token 仍然存在：确认链接不能再把订阅复活，退订链接重复点也是幂等的。
func TestWeeklyUnsubscribeThenConfirmKeepsUnsubscribed(t *testing.T) {
	s := newTestAPI(t)
	sub := s.weeklySub(t, "gone@example.com", "gone-token")

	for round := 1; round <= 2; round++ {
		if status, data := s.do(t, "POST", "/api/weekly/unsubscribe", "", map[string]string{"token": "gone-token"}); status != http.StatusOK {
			t.Fatalf("第 %d 次退订应 200: %d %v", round, status, data)
		}
	}
	var afterUnsub models.WeeklySubscription
	if err := s.api.DB.First(&afterUnsub, sub.ID).Error; err != nil {
		t.Fatalf("读取订阅失败: %v", err)
	}
	if afterUnsub.Confirmed || afterUnsub.UnsubscribedAt == nil {
		t.Fatalf("退订后应为「未确认 + 有退订时间」: %+v", afterUnsub)
	}

	code, headers, _ := s.raw(t, "GET", "/api/weekly/confirm?token=gone-token", "")
	if code != http.StatusFound || headers.Get("Location") != "/weekly?status=confirmed" {
		t.Fatalf("退订后确认链接仍应 302 回结果页: %d %q", code, headers.Get("Location"))
	}
	var afterConfirm models.WeeklySubscription
	if err := s.api.DB.First(&afterConfirm, sub.ID).Error; err != nil {
		t.Fatalf("读取订阅失败: %v", err)
	}
	if afterConfirm.Confirmed {
		t.Fatal("已退订的订阅不应被确认链接重新激活")
	}
}

// 退订接口对未知 token 同样返回 200（与订阅一样不泄露 token 是否存在）。
func TestWeeklyUnsubscribeUnknownToken(t *testing.T) {
	s := newTestAPI(t)
	if status, data := s.do(t, "POST", "/api/weekly/unsubscribe", "", map[string]string{"token": "no-such-token"}); status != http.StatusOK {
		t.Fatalf("未知 token 退订应 200: %d %v", status, data)
	}
	if status, _ := s.do(t, "POST", "/api/weekly/unsubscribe", "", map[string]string{}); status != http.StatusBadRequest {
		t.Fatalf("缺少 token 应 400: %d", status)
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
