package handlers_test

import (
	"fmt"
	"folio/server/config"
	"folio/server/db"
	"folio/server/models"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestScheduledPublishing(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "scheduler")

	future := time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)
	status, data := s.do(t, "POST", "/api/docs", token, map[string]any{
		"kind": "article", "title": "定时发布测试", "content": "到点后自动公开的正文。",
		"status": "scheduled", "publishAt": future,
	})
	if status != http.StatusCreated {
		t.Fatalf("创建定时内容失败: %d %v", status, data)
	}
	doc := obj(data, "doc")
	id := uint(number(doc["id"]))
	if doc["status"] != models.StatusScheduled || doc["publishAt"] == nil {
		t.Fatalf("定时内容状态不正确: %v", doc)
	}

	status, data = s.do(t, "GET", "/api/docs?kind=article&status=all", "", nil)
	if status != http.StatusOK || len(list(data, "items")) != 0 {
		t.Fatalf("未到点的内容不应出现在公开列表: %d %v", status, data)
	}
	status, _ = s.do(t, "GET", fmt.Sprintf("/api/docs/%d", id), "", nil)
	if status != http.StatusNotFound {
		t.Fatalf("访客不应读到定时内容，实际 %d", status)
	}
	status, data = s.do(t, "GET", "/api/me/docs?status=scheduled", token, nil)
	if status != http.StatusOK || len(list(data, "items")) != 1 {
		t.Fatalf("作者应能在个人列表看到定时内容: %d %v", status, data)
	}
	status, _ = s.do(t, "GET", fmt.Sprintf("/api/docs/%d", id), token, nil)
	if status != http.StatusOK {
		t.Fatalf("作者应能预览定时内容，实际 %d", status)
	}

	past := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	status, _ = s.do(t, "POST", "/api/docs", token, map[string]any{
		"kind": "article", "title": "错误的定时时间", "content": "正文",
		"status": "scheduled", "publishAt": past,
	})
	if status != http.StatusBadRequest {
		t.Fatalf("过去的定时时间应被拒绝，实际 %d", status)
	}

	s.api.DB.Model(&models.Document{}).Where("id = ?", id).UpdateColumn("publish_at", time.Now().Add(-time.Minute))
	if err := db.PublishScheduled(s.api.DB); err != nil {
		t.Fatalf("执行定时发布失败: %v", err)
	}
	status, data = s.do(t, "GET", fmt.Sprintf("/api/docs/%d", id), "", nil)
	if status != http.StatusOK || obj(data, "doc")["status"] != models.StatusPublished {
		t.Fatalf("到点后应公开: %d %v", status, data)
	}
	if obj(data, "doc")["publishedAt"] == nil || obj(data, "doc")["publishAt"] != nil {
		t.Fatalf("到点发布后应写入发布时间并清空定时时间: %v", data)
	}
}

func TestNotificationReadAndFilters(t *testing.T) {
	s := newTestAPI(t)
	aliceToken, aliceID := s.register(t, "notifyalice")
	bobToken, bobID := s.register(t, "notifybob")
	legacyRow(t, s, &models.Notification{UserID: aliceID, ActorID: bobID, Type: models.NotifyFollow})

	status, created := s.do(t, "POST", "/api/docs", aliceToken, map[string]any{
		"kind": "article", "title": "通知测试文章", "content": "正文", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建文章失败: %d %v", status, created)
	}
	docID := uint(number(obj(created, "doc")["id"]))

	if status, data := s.do(t, "POST", "/api/docs/"+itoa(docID)+"/like", bobToken, nil); status != http.StatusOK {
		t.Fatalf("点赞失败: %d %v", status, data)
	}
	if status, data := s.do(t, "POST", "/api/docs/"+itoa(docID)+"/comments", bobToken, map[string]string{"content": "通知测试评论"}); status != http.StatusCreated {
		t.Fatalf("评论失败: %d %v", status, data)
	}

	status, data := s.do(t, "GET", "/api/notifications", aliceToken, nil)
	counts := obj(data, "counts")
	if status != http.StatusOK || number(counts["all"]) != 3 || number(counts["follow"]) != 1 ||
		number(counts["like"]) != 1 || number(counts["comment"]) != 1 || number(data["unread"]) != 3 {
		t.Fatalf("通知计数不正确: %d %v", status, data)
	}

	status, data = s.do(t, "GET", "/api/notifications?type=follow", aliceToken, nil)
	followItems := list(data, "items")
	if status != http.StatusOK || len(followItems) != 1 || followItems[0].(map[string]any)["type"] != models.NotifyFollow {
		t.Fatalf("按类型筛选通知失败: %d %v", status, data)
	}
	noticeID := uint(number(followItems[0].(map[string]any)["id"]))

	if status, data := s.do(t, "POST", fmt.Sprintf("/api/notifications/%d/read", noticeID), bobToken, nil); status != http.StatusNotFound {
		t.Fatalf("不能标记别人的通知为已读，实际 %d %v", status, data)
	}
	status, data = s.do(t, "POST", fmt.Sprintf("/api/notifications/%d/read", noticeID), aliceToken, nil)
	if status != http.StatusOK || number(data["unread"]) != 2 {
		t.Fatalf("单条已读失败: %d %v", status, data)
	}
	status, data = s.do(t, "GET", "/api/notifications?unread=1", aliceToken, nil)
	if status != http.StatusOK || len(list(data, "items")) != 2 || number(data["unread"]) != 2 {
		t.Fatalf("只看未读筛选失败: %d %v", status, data)
	}
	status, _ = s.do(t, "POST", "/api/notifications/read", aliceToken, nil)
	if status != http.StatusOK {
		t.Fatalf("全部已读失败: %d", status)
	}
	status, data = s.do(t, "GET", "/api/notifications?unread=1", aliceToken, nil)
	if status != http.StatusOK || len(list(data, "items")) != 0 || number(data["unread"]) != 0 {
		t.Fatalf("全部已读后仍有未读: %d %v", status, data)
	}

}

func TestSessionManagement(t *testing.T) {
	s := newTestAPI(t)
	token1, _ := s.register(t, "sessionalice")

	login := func() string {
		status, data := s.do(t, "POST", "/api/auth/login", "", map[string]string{
			"username": "sessionalice", "password": "password123",
		})
		if status != http.StatusOK {
			t.Fatalf("登录失败: %d %v", status, data)
		}
		return data["token"].(string)
	}
	token2 := login()

	status, data := s.do(t, "GET", "/api/me/sessions", token1, nil)
	items := list(data, "items")
	if status != http.StatusOK || len(items) != 2 {
		t.Fatalf("登录设备列表不正确: %d %v", status, data)
	}
	currentCount := 0
	otherID := uint(0)
	for _, raw := range items {
		item := raw.(map[string]any)
		if item["current"] == true {
			currentCount++
		} else {
			otherID = uint(number(item["id"]))
		}
		if item["device"] == "" || item["lastSeenAt"] == nil {
			t.Fatalf("设备信息不完整: %v", item)
		}
	}
	if currentCount != 1 || otherID == 0 {
		t.Fatalf("当前设备标记不正确: %v", items)
	}

	if status, resp := s.do(t, "DELETE", fmt.Sprintf("/api/me/sessions/%d", otherID), token1, nil); status != http.StatusOK || resp["current"] != false {
		t.Fatalf("退出指定设备失败: %d %v", status, resp)
	}
	if status, _ := s.do(t, "GET", "/api/me", token2, nil); status != http.StatusUnauthorized {
		t.Fatalf("已撤销会话仍然有效，实际 %d", status)
	}
	if status, _ := s.do(t, "GET", "/api/me", token1, nil); status != http.StatusOK {
		t.Fatalf("当前会话不应被撤销，实际 %d", status)
	}

	token3 := login()
	if status, resp := s.do(t, "POST", "/api/me/sessions/revoke-others", token1, nil); status != http.StatusOK || number(resp["revoked"]) != 1 {
		t.Fatalf("退出其他设备失败: %d %v", status, resp)
	}
	if status, _ := s.do(t, "GET", "/api/me", token3, nil); status != http.StatusUnauthorized {
		t.Fatalf("其他设备会话仍然有效，实际 %d", status)
	}
	if status, _ := s.do(t, "GET", "/api/me", token1, nil); status != http.StatusOK {
		t.Fatalf("退出其他设备不应影响当前会话，实际 %d", status)
	}

	if status, _ := s.do(t, "POST", "/api/me/sessions/revoke-all", token1, nil); status != http.StatusOK {
		t.Fatalf("退出所有设备失败: %d", status)
	}
	if status, _ := s.do(t, "GET", "/api/me", token1, nil); status != http.StatusUnauthorized {
		t.Fatalf("退出所有设备后旧 token 仍然有效，实际 %d", status)
	}
	token4 := login()
	if status, _ := s.do(t, "GET", "/api/me", token4, nil); status != http.StatusOK {
		t.Fatalf("退出所有设备后新登录应可用，实际 %d", status)
	}

	if status, _ := s.do(t, "POST", "/api/auth/logout", token4, nil); status != http.StatusOK {
		t.Fatalf("登出失败: %d", status)
	}
	if status, _ := s.do(t, "GET", "/api/me", token4, nil); status != http.StatusUnauthorized {
		t.Fatalf("无 Redis 时登出后 token 仍有效，实际 %d", status)
	}
}

func TestRateLimits(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "rateowner")

	// 登录：同一用户名连续失败 10 次后，第 11 次返回 429。
	for i := 0; i < 10; i++ {
		status, data := s.do(t, "POST", "/api/auth/login", "", map[string]string{
			"username": "rateowner", "password": "wrong-password",
		})
		if status != http.StatusUnauthorized {
			t.Fatalf("第 %d 次错误登录应返回 401，实际 %d %v", i+1, status, data)
		}
	}
	if status, data := s.do(t, "POST", "/api/auth/login", "", map[string]string{
		"username": "rateowner", "password": "wrong-password",
	}); status != http.StatusTooManyRequests {
		t.Fatalf("登录超过限制应返回 429，实际 %d %v", status, data)
	}

	// 评论：同一用户每分钟最多 10 条。
	status, created := s.do(t, "POST", "/api/docs", token, map[string]any{
		"kind": "article", "title": "限流测试文章", "content": "正文", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建文章失败: %d %v", status, created)
	}
	docID := uint(number(obj(created, "doc")["id"]))
	for i := 0; i < 10; i++ {
		status, data := s.do(t, "POST", fmt.Sprintf("/api/docs/%d/comments", docID), token, map[string]string{
			"content": fmt.Sprintf("限流评论 %d", i+1),
		})
		if status != http.StatusCreated {
			t.Fatalf("第 %d 条评论失败: %d %v", i+1, status, data)
		}
	}
	if status, data := s.do(t, "POST", fmt.Sprintf("/api/docs/%d/comments", docID), token, map[string]string{
		"content": "超出限制的评论",
	}); status != http.StatusTooManyRequests {
		t.Fatalf("评论超过限制应返回 429，实际 %d %v", status, data)
	}
}

func TestRegisterRateLimit(t *testing.T) {
	s := newTestAPI(t)
	for i := 0; i < 5; i++ {
		status, data := s.do(t, "POST", "/api/auth/register", "", map[string]string{
			"username": fmt.Sprintf("ratereg%d", i),
			"nickname": fmt.Sprintf("ratereg%d", i),
			"email":    fmt.Sprintf("ratereg%d@example.com", i),
			"password": "password123",
		})
		if status != http.StatusCreated {
			t.Fatalf("第 %d 次注册失败: %d %v", i+1, status, data)
		}
	}
	if status, data := s.do(t, "POST", "/api/auth/register", "", map[string]string{
		"username": "ratereg5", "nickname": "ratereg5", "email": "ratereg5@example.com", "password": "password123",
	}); status != http.StatusTooManyRequests {
		t.Fatalf("注册超过限制应返回 429，实际 %d %v", status, data)
	}
}

func TestInteractionEmailDisabled(t *testing.T) {
	s := newTestAPI(t)
	aliceToken, _ := s.register(t, "emailalice")
	bobToken, _ := s.register(t, "emailbob")
	mailer := &recordingMailer{messages: make(chan mailMessage, 4)}
	s.api.Mail = mailer

	status, created := s.do(t, "POST", "/api/docs", aliceToken, map[string]any{
		"kind": "article", "title": "邮件通知测试", "content": "正文", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建文章失败: %d %v", status, created)
	}
	docID := uint(number(obj(created, "doc")["id"]))

	settings := map[string]any{
		"openFollow": true, "openFans": true, "openPrivateChat": true,
		"openCommentMessage": true, "openDiggMessage": true,
		"openFollowMessage": true, "openAccessMessage": true,
		"emailNotify": true, "openCollect": false, "homeStyle": "cover",
	}
	if status, data := s.do(t, "PUT", "/api/me/settings", aliceToken, settings); status != http.StatusOK {
		t.Fatalf("兼容旧设置失败: %d %v", status, data)
	}

	if status, data := s.do(t, "POST", fmt.Sprintf("/api/docs/%d/comments", docID), bobToken, map[string]string{
		"content": "邮件评论内容",
	}); status != http.StatusCreated {
		t.Fatalf("评论失败: %d %v", status, data)
	}
	if status, data := s.do(t, "POST", fmt.Sprintf("/api/docs/%d/like", docID), bobToken, nil); status != http.StatusOK {
		t.Fatalf("点赞失败: %d %v", status, data)
	}
	select {
	case msg := <-mailer.messages:
		t.Fatalf("互动不应发送邮件: %+v", msg)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestWikiLinksAndBacklinks(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "wikialice")

	create := func(title, content, status string, private bool) uint {
		statusCode, data := s.do(t, "POST", "/api/docs", ownerToken, map[string]any{
			"kind": "doc", "title": title, "content": content, "status": status, "private": private,
		})
		if statusCode != http.StatusCreated {
			t.Fatalf("创建内容失败: %d %v", statusCode, data)
		}
		return uint(number(obj(data, "doc")["id"]))
	}
	targetID := create("目标文章", "这是目标内容。", "published", false)
	sourceID := create("引用文章", "延伸阅读：[[目标文章]]。", "published", false)
	aliasID := create("带章节的双链", "[[目标文章#第二节|详情]] 和 [[目标文章|原文]]。", "published", false)
	create("私密引用", "[[目标文章#开头|私密]]", "published", true)
	create("草稿标题", "草稿内容", "draft", false)
	statusCode, privateData := s.do(t, "POST", "/api/docs", ownerToken, map[string]any{
		"kind": "doc", "title": "私密文档", "content": "私密内容", "status": "published", "private": true,
	})
	if statusCode != http.StatusCreated {
		t.Fatalf("创建私密文档失败: %d %v", statusCode, privateData)
	}
	privateID := uint(number(obj(privateData, "doc")["id"]))

	status, data := s.do(t, "GET", fmt.Sprintf("/api/docs/%d/backlinks", targetID), "", nil)
	items := list(data, "items")
	got := map[uint]bool{}
	for _, item := range items {
		got[uint(number(item.(map[string]any)["id"]))] = true
	}
	if status != http.StatusOK || len(items) != 2 || !got[sourceID] || !got[aliasID] {
		t.Fatalf("反向链接不正确: %d %v", status, data)
	}

	status, data = s.do(t, "GET", "/api/doc-links", "", nil)
	links := list(data, "items")
	titles := map[string]bool{}
	for _, raw := range links {
		titles[raw.(map[string]any)["title"].(string)] = true
	}
	if status != http.StatusOK || !titles["目标文章"] || !titles["引用文章"] || titles["草稿标题"] || titles["私密文档"] {
		t.Fatalf("链接索引可见性不正确: %d %v", status, data)
	}
	if uint(number(items[0].(map[string]any)["id"])) == privateID {
		t.Fatalf("私密内容不应出现在反向链接里")
	}
}

func TestCommentMentions(t *testing.T) {
	s := newTestAPI(t)
	aliceToken, aliceID := s.register(t, "mentionalice")
	bobToken, _ := s.register(t, "mentionbob")
	carolToken, _ := s.register(t, "mentioncarol")

	status, created := s.do(t, "POST", "/api/docs", aliceToken, map[string]any{
		"kind": "article", "title": "提及测试文章", "content": "正文", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建文章失败: %d %v", status, created)
	}
	docID := uint(number(obj(created, "doc")["id"]))

	if status, data := s.do(t, "POST", fmt.Sprintf("/api/docs/%d/comments", docID), bobToken, map[string]string{
		"content": "@mentioncarol 和 @mentionalice 来看这条评论",
	}); status != http.StatusCreated {
		t.Fatalf("评论失败: %d %v", status, data)
	}

	status, data := s.do(t, "GET", "/api/notifications?type=mention", carolToken, nil)
	items := list(data, "items")
	if status != http.StatusOK || len(items) != 0 {
		t.Fatalf("不应发送提及通知: %d %v", status, data)
	}
	status, data = s.do(t, "GET", "/api/notifications?type=mention", aliceToken, nil)
	if status != http.StatusOK || len(list(data, "items")) != 0 {
		t.Fatalf("作者已收到评论通知时不应重复收到提及通知: %d %v", status, data)
	}
	status, data = s.do(t, "GET", "/api/notifications?type=comment", aliceToken, nil)
	if status != http.StatusOK || len(list(data, "items")) != 1 {
		t.Fatalf("作者应收到一条评论通知: %d %v", status, data)
	}
	_ = aliceID
}

func TestAIDocContext(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "aifeedback")

	status, data := s.do(t, "POST", "/api/ai/ask", token, map[string]any{
		"question": "针对不存在的内容提问", "provider": "deepseek", "model": "deepseek-chat",
		"apiKey": "sk-test-1234567890abcdef", "mode": "strict", "docID": 999999,
	})
	if status != http.StatusNotFound {
		t.Fatalf("针对不存在内容的提问应返回 404，实际 %d %v", status, data)
	}
}

func TestAISummaryAdminConfiguration(t *testing.T) {
	payloadText := `{"title":"后台配置标题","abstract":"后台配置摘要","tags":["配置","AI"]}`
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"id":"msg_test","type":"message","role":"assistant","model":"claude-opus-5-5","content":[{"type":"text","text":%s}],"stop_reason":"end_turn","stop_sequence":null,"usage":{"input_tokens":10,"output_tokens":20}}`, strconv.Quote(payloadText))
	}))
	defer fake.Close()

	s := newTestAPI(t, func(cfg *config.Config) {
		cfg.AIBaseURL = fake.URL
		cfg.AIModel = "claude-opus-5-5"
	})
	ownerToken, _ := s.register(t, "aisummaryowner")
	readerToken, _ := s.register(t, "aisummaryreader")

	status, data := s.do(t, "GET", "/api/admin/ai-summary", ownerToken, nil)
	if status != http.StatusOK || data["enabled"] != false || data["source"] != "none" {
		t.Fatalf("未配置 AI 摘要状态不正确: %d %v", status, data)
	}
	if len(list(data, "providers")) == 0 {
		t.Fatalf("AI 摘要服务商列表为空: %v", data)
	}

	status, data = s.do(t, "PUT", "/api/admin/ai-summary", ownerToken, map[string]any{
		"enabled": true, "provider": "anthropic", "model": "claude-opus-5-5", "apiKey": "sk-ant-test-1234567890",
	})
	if status != http.StatusOK || data["enabled"] != true || data["source"] != "database" || data["hasKey"] != true {
		t.Fatalf("保存 AI 摘要配置失败: %d %v", status, data)
	}
	var row models.AISummarySetting
	if err := s.api.DB.First(&row, 1).Error; err != nil || row.APIKey == "" || row.APIKey == "sk-ant-test-1234567890" {
		t.Fatalf("AI 摘要 Key 未加密落库: %+v err=%v", row, err)
	}

	status, data = s.do(t, "GET", "/api/ai/status", ownerToken, nil)
	if status != http.StatusOK || data["enabled"] != true || data["source"] != "database" {
		t.Fatalf("AI 摘要状态没有反映网页配置: %d %v", status, data)
	}
	status, data = s.do(t, "POST", "/api/ai/analyze", ownerToken, map[string]any{
		"content": "这是一篇足够长的测试正文，用来验证超级管理员配置的 AI 摘要服务是否能够正常调用。",
	})
	if status != http.StatusOK || data["title"] != "后台配置标题" {
		t.Fatalf("网页配置的 AI 摘要调用失败: %d %v", status, data)
	}

	status, _ = s.do(t, "PUT", "/api/admin/ai-summary", readerToken, map[string]any{
		"enabled": true, "provider": "anthropic", "model": "claude-opus-5-5", "apiKey": "sk-ant-test-1234567890",
	})
	if status != http.StatusForbidden {
		t.Fatalf("读者不应能配置 AI 摘要，实际 %d", status)
	}

	status, _ = s.do(t, "PUT", "/api/admin/ai-summary", ownerToken, map[string]any{
		"enabled": false, "provider": "anthropic", "model": "claude-opus-5-5",
	})
	if status != http.StatusOK {
		t.Fatalf("关闭 AI 摘要失败: %d", status)
	}
	status, _ = s.do(t, "POST", "/api/ai/analyze", ownerToken, map[string]any{
		"content": "这是一篇足够长的测试正文，用来验证关闭 AI 摘要后接口不再可用。",
	})
	if status != http.StatusServiceUnavailable {
		t.Fatalf("关闭后 AI 摘要应不可用，实际 %d", status)
	}

	status, data = s.do(t, "DELETE", "/api/admin/ai-summary", ownerToken, nil)
	if status != http.StatusOK || data["source"] != "none" || data["enabled"] != false {
		t.Fatalf("清除 AI 摘要配置失败: %d %v", status, data)
	}
}

func TestDocParentOwnershipAndAuthorVisibility(t *testing.T) {
	s := newTestAPI(t)
	rootToken, _ := s.register(t, "root") // 首位注册用户是超级管理员
	aliceToken, aliceID := s.register(t, "ownalice")
	bobToken, bobID := s.register(t, "ownbob")
	readerToken, _ := s.register(t, "ownreader")
	for _, id := range []uint{aliceID, bobID} {
		if status, _ := s.do(t, "PUT", "/api/admin/users/"+itoa(id)+"/role", rootToken, map[string]any{"role": "admin"}); status != http.StatusOK {
			t.Fatalf("提升文档作者失败: %d", status)
		}
	}
	createDoc := func(token, title string, extra map[string]any) uint {
		t.Helper()
		body := map[string]any{"kind": "doc", "title": title, "content": "正文内容。", "status": "published"}
		for k, v := range extra {
			body[k] = v
		}
		status, data := s.do(t, "POST", "/api/docs", token, body)
		if status != http.StatusCreated {
			t.Fatalf("创建文档 %s 失败: %d %v", title, status, data)
		}
		return uint(number(obj(data, "doc")["id"]))
	}

	aID := createDoc(aliceToken, "甲的文档", nil)
	bID := createDoc(bobToken, "乙的私密文档", map[string]any{"private": true})

	// 作者视角：正常路径下就能看见自己的文档。
	status, detail := s.do(t, "GET", "/api/docs/"+itoa(aID), aliceToken, nil)
	var data map[string]any
	if status != http.StatusOK {
		t.Fatalf("作者读取自己的文档失败: %d %v", status, detail)
	}
	// 乙把自己的文档设为私密，甲不受影响。
	if status, _ := s.do(t, "PUT", "/api/docs/"+itoa(bID), bobToken, map[string]any{
		"title": "乙的私密文档", "content": "正文内容。", "status": "published", "private": true,
	}); status != http.StatusOK {
		t.Fatalf("乙设置私密失败: %d", status)
	}

	// 跨用户挂载被拒：甲不能把自有文档挂到乙的文档下。
	status, data = s.do(t, "PUT", "/api/docs/"+itoa(aID), aliceToken, map[string]any{
		"title": "甲的文档", "content": "正文内容。", "status": "published", "parentID": bID,
	})
	if status != http.StatusBadRequest || data["error"] != "不能把内容挂到他人文档下" {
		t.Fatalf("挂载他人文档应 400 并给出归属提示: %d %v", status, data)
	}
	// 创建时同样被拒。
	status, data = s.do(t, "POST", "/api/docs", aliceToken, map[string]any{
		"kind": "doc", "title": "甲的新文档", "content": "正文内容。", "status": "published", "parentID": bID,
	})
	if status != http.StatusBadRequest || data["error"] != "不能把内容挂到他人文档下" {
		t.Fatalf("创建时挂他人文档下应 400: %d %v", status, data)
	}
	// 超管豁免：与 canEdit 能编辑他人文档的语义一致。
	gID := createDoc(rootToken, "超管的文档", nil)
	if status, _ := s.do(t, "PUT", "/api/docs/"+itoa(gID), rootToken, map[string]any{
		"title": "超管的文档", "content": "正文内容。", "status": "published", "parentID": bID,
	}); status != http.StatusOK {
		t.Fatalf("超管挂载他人文档下应放行: %d", status)
	}
	// 合法挂载不受影响：同作者父级、以及挂回根。
	hID := createDoc(aliceToken, "甲的另一篇", nil)
	if status, _ := s.do(t, "PUT", "/api/docs/"+itoa(hID), aliceToken, map[string]any{
		"title": "甲的另一篇", "content": "正文内容。", "status": "published", "parentID": aID,
	}); status != http.StatusOK {
		t.Fatalf("挂到同作者文档下应放行: %d", status)
	}
	if status, _ := s.do(t, "PUT", "/api/docs/"+itoa(hID), aliceToken, map[string]any{
		"title": "甲的另一篇", "content": "正文内容。", "status": "published",
	}); status != http.StatusOK {
		t.Fatalf("挂回根目录应放行: %d", status)
	}

	// 历史数据模拟：绕过接口直接改库，把甲的文档挂到乙的私密文档之下（修复前的漏洞产物）。
	if err := s.api.DB.Model(&models.Document{}).Where("id = ?", aID).
		Update("parent_id", bID).Error; err != nil {
		t.Fatalf("构造历史数据失败: %v", err)
	}
	// 自我失踪修复：作者仍能看到自己的文档详情。
	status, detail = s.do(t, "GET", "/api/docs/"+itoa(aID), aliceToken, nil)
	if status != http.StatusOK {
		t.Fatalf("挂在他人私密父级下的历史文档，作者应仍可见: %d %v", status, detail)
	}
	// 作者的"我的文档"也不该把自己藏起来。
	status, mine := s.do(t, "GET", "/api/me/docs", aliceToken, nil)
	if status != http.StatusOK || !containsDoc(list(mine, "items"), aID) {
		t.Fatalf("我的文档应包含作者自己的历史数据文档: %d %v", status, mine)
	}
	// 无关读者依然被乙的私密祖先挡住：作者短路不是越权泄漏。
	status, _ = s.do(t, "GET", "/api/docs/"+itoa(aID), readerToken, nil)
	if status != http.StatusForbidden {
		t.Fatalf("无关读者不应看到他人私密子树内的文档，实际 %d", status)
	}
}

func TestDocCreateDedupeKey(t *testing.T) {
	s := newTestAPI(t)
	rootToken, rootID := s.register(t, "deduperoot") // 首位注册用户是超级管理员
	staffToken, staffID := s.register(t, "dedupestaff")
	if status, _ := s.do(t, "PUT", "/api/admin/users/"+itoa(staffID)+"/role", rootToken, map[string]any{"role": "admin"}); status != http.StatusOK {
		t.Fatalf("提升员工失败: %d", status)
	}
	countDedupe := func(authorID uint, key string) int64 {
		t.Helper()
		var n int64
		if err := s.api.DB.Model(&models.Document{}).Where("author_id = ? AND dedupe_key = ?", authorID, key).Count(&n).Error; err != nil {
			t.Fatalf("统计 dedupe 行数失败: %v", err)
		}
		return n
	}

	// 同键两次 POST 且内容改动：第二次 200 + deduped，同 id 的行被新载荷覆盖，库中仍只有 1 行。
	status, first := s.do(t, "POST", "/api/docs", rootToken, map[string]any{
		"kind": "doc", "title": "续传章节", "content": "正文一。", "status": "published", "dedupe": "batch-7-2",
	})
	if status != http.StatusCreated || first["deduped"] == true {
		t.Fatalf("首次带键创建应 201 且非 deduped: %d %v", status, first)
	}
	firstID := uint(number(obj(first, "doc")["id"]))
	status, second := s.do(t, "POST", "/api/docs", rootToken, map[string]any{
		"kind": "doc", "title": "续传章节改名", "content": "正文二。", "status": "published", "dedupe": "batch-7-2",
	})
	if status != http.StatusOK || second["deduped"] != true {
		t.Fatalf("重复键应 200 并标记 deduped: %d %v", status, second)
	}
	if got := uint(number(obj(second, "doc")["id"])); got != firstID {
		t.Fatalf("重复键应返回同一文档: want %d got %d", firstID, got)
	}
	if obj(second, "doc")["title"] != "续传章节改名" {
		t.Fatalf("dedupe 命中且内容改动应返回编辑后的新标题: %v", second)
	}
	var merged models.Document
	if err := s.api.DB.First(&merged, firstID).Error; err != nil {
		t.Fatalf("读取被覆盖文档失败: %v", err)
	}
	if merged.Title != "续传章节改名" || merged.Content != "正文二。" || merged.Abstract != "正文二。" {
		t.Fatalf("dedupe 命中应把编辑后的标题/正文/摘要落库: %+v", merged)
	}
	if merged.Kind != "doc" || merged.AuthorID != rootID {
		t.Fatalf("dedupe 覆盖不应改变 kind/author: %+v", merged)
	}
	if n := countDedupe(rootID, "batch-7-2"); n != 1 {
		t.Fatalf("同键应只有 1 行，实际 %d", n)
	}

	// 同键同载荷重放：不触发覆盖（updated_at 哨兵保持不变）。
	sentinel := time.Now().Add(-time.Hour).UTC().Round(time.Second)
	if err := s.api.DB.Model(&models.Document{}).Where("id = ?", firstID).
		UpdateColumn("updated_at", sentinel).Error; err != nil {
		t.Fatalf("设置 updated_at 哨兵失败: %v", err)
	}
	status, replay := s.do(t, "POST", "/api/docs", rootToken, map[string]any{
		"kind": "doc", "title": "续传章节改名", "content": "正文二。", "status": "published", "dedupe": "batch-7-2",
	})
	if status != http.StatusOK || replay["deduped"] != true {
		t.Fatalf("同键同载荷应仍命中 dedupe: %d %v", status, replay)
	}
	var unchanged models.Document
	if err := s.api.DB.Select("updated_at").First(&unchanged, firstID).Error; err != nil {
		t.Fatalf("读取哨兵文档失败: %v", err)
	}
	if !unchanged.UpdatedAt.UTC().Round(time.Second).Equal(sentinel) {
		t.Fatalf("同载荷重放不应触发覆盖写入（updated_at 应不变）: want %v got %v", sentinel, unchanged.UpdatedAt)
	}

	// 再次改动内容：覆盖生效且 updated_at 被刷新。
	if _, changed := s.do(t, "POST", "/api/docs", rootToken, map[string]any{
		"kind": "doc", "title": "续传章节改名", "content": "正文三。", "status": "published", "dedupe": "batch-7-2",
	}); changed["deduped"] != true {
		t.Fatalf("改动重放应命中 dedupe: %v", changed)
	}
	var refreshed models.Document
	if err := s.api.DB.First(&refreshed, firstID).Error; err != nil {
		t.Fatalf("读取覆盖后文档失败: %v", err)
	}
	if refreshed.Content != "正文三。" || !refreshed.UpdatedAt.After(sentinel) {
		t.Fatalf("改动重放应覆盖正文并刷新 updated_at: %+v", refreshed)
	}

	// 不带 dedupe：正常各建一行，互不合并。
	ids := map[uint]bool{}
	for i := 0; i < 2; i++ {
		status, data := s.do(t, "POST", "/api/docs", staffToken, map[string]any{
			"kind": "doc", "title": "无键文档", "content": "正文。", "status": "published",
		})
		if status != http.StatusCreated || data["deduped"] == true {
			t.Fatalf("无键创建应 201: %d %v", status, data)
		}
		ids[uint(number(obj(data, "doc")["id"]))] = true
	}
	if len(ids) != 2 {
		t.Fatalf("无键两次创建应为不同文档: %v", ids)
	}

	// 非法键（含非法字符/超长）被忽略，照常创建且不落键。
	for i := 0; i < 2; i++ {
		status, data := s.do(t, "POST", "/api/docs", staffToken, map[string]any{
			"kind": "doc", "title": "脏键文档", "content": "正文。", "status": "published",
			"dedupe": "bad key!" + strings.Repeat("x", 64),
		})
		if status != http.StatusCreated || data["deduped"] == true {
			t.Fatalf("非法键应被忽略并正常创建: %d %v", status, data)
		}
	}
	if n := countDedupe(staffID, "bad key!"+strings.Repeat("x", 64)); n != 0 {
		t.Fatalf("非法键不应写入 dedupe_key: %d", n)
	}

	// 不同作者同键互不影响。
	status, other := s.do(t, "POST", "/api/docs", staffToken, map[string]any{
		"kind": "doc", "title": "员工同键", "content": "正文。", "status": "published", "dedupe": "batch-7-2",
	})
	if status != http.StatusCreated || other["deduped"] == true {
		t.Fatalf("他人同键不应命中幂等: %d %v", status, other)
	}
	if uint(number(obj(other, "doc")["id"])) == firstID {
		t.Fatalf("他人同键不应返回他人文档")
	}
}
