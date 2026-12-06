package handlers_test

import (
	"net/http"
	"testing"

	"folio/server/models"
)

// 审核闭环（第 12 条）：每个动作都要留痕（审核人/时间/理由）、进操作日志，
// 并给作者发带理由的通知。提问驳回此前完全不通知作者，是最容易"石沉大海"的一类。
func TestModerationRejectNotifiesWithReasonAndLogs(t *testing.T) {
	s := newTestAPI(t)
	rootToken, _ := s.register(t, "modroot")
	adminToken := s.promoteAdmin(t, rootToken, "modstaff")
	readerToken, readerID := s.register(t, "modreader")

	status, _ := s.do(t, "POST", "/api/shouts", readerToken, map[string]any{"content": "一条待审留言"})
	if status != http.StatusCreated {
		t.Fatalf("留言失败: %d", status)
	}
	var shout models.Shout
	if err := s.api.DB.Where("user_id = ?", readerID).First(&shout).Error; err != nil {
		t.Fatalf("找不到留言: %v", err)
	}
	status, _ = s.do(t, "POST", "/api/admin/moderation/shouts/"+itoa(shout.ID)+"/reject", adminToken, map[string]any{"reason": "内容与站点无关"})
	if status != http.StatusOK {
		t.Fatalf("驳回留言失败: %d", status)
	}
	var stored models.Shout
	s.api.DB.First(&stored, shout.ID)
	if stored.Status != models.ModerationRejected || stored.Reason != "内容与站点无关" || stored.HandledBy == 0 || stored.HandledAt == nil {
		t.Fatalf("留言驳回未留痕: %+v", stored)
	}

	// 提问驳回必须通知作者，且通知里带理由。
	status, _ = s.do(t, "POST", "/api/questions", readerToken, map[string]any{"content": "一个会被驳的问题"})
	if status != http.StatusCreated {
		t.Fatalf("提问失败: %d", status)
	}
	var q models.Question
	if err := s.api.DB.Where("user_id = ?", readerID).First(&q).Error; err != nil {
		t.Fatalf("找不到提问: %v", err)
	}
	status, _ = s.do(t, "POST", "/api/admin/moderation/questions/"+itoa(q.ID)+"/reject", adminToken, map[string]any{"reason": "重复提问"})
	if status != http.StatusOK {
		t.Fatalf("驳回提问失败: %d", status)
	}
	var n int64
	s.api.DB.Model(&models.Notification{}).
		Where("user_id = ? AND type = ?", readerID, models.NotifyModeration).
		Count(&n)
	if n == 0 {
		t.Fatal("提问被驳回后作者没有收到任何审核通知")
	}
	var notif models.Notification
	s.api.DB.Where("user_id = ? AND type = ?", readerID, models.NotifyModeration).Order("id DESC").First(&notif)
	if notif.Content == "" || !contains(notif.Content, "重复提问") {
		t.Fatalf("驳回通知应带理由，实际 %q", notif.Content)
	}

	// 操作日志里有审核记录。
	var logs int64
	s.api.DB.Model(&models.OperationLog{}).Where("target_type = ?", "moderation").Count(&logs)
	if logs < 2 {
		t.Fatalf("审核动作应进操作日志，实际只有 %d 条", logs)
	}
}

// 被驳回的合集必须能重投：作者改内容后回到待审，并清掉上一轮理由。
func TestRejectedCollectionCanResubmit(t *testing.T) {
	s := newTestAPI(t)
	rootToken, _ := s.register(t, "colroot")
	adminToken := s.promoteAdmin(t, rootToken, "colstaff")
	readerToken, _ := s.register(t, "colreader")

	status, created := s.do(t, "POST", "/api/collections", readerToken, map[string]any{
		"title": "会被驳回的策展", "visibility": "public", "items": []map[string]any{},
	})
	if status != http.StatusCreated {
		t.Fatalf("创建策展失败: %d", status)
	}
	id := uint(number(obj(created, "collection")["id"]))
	if status, _ := s.do(t, "POST", "/api/admin/moderation/collections/"+itoa(id)+"/reject", adminToken, map[string]any{"reason": "内容太少"}); status != http.StatusOK {
		t.Fatalf("驳回策展失败: %d", status)
	}

	var rejected models.Collection
	s.api.DB.First(&rejected, id)
	if rejected.Status != models.ModerationRejected || rejected.Reason != "内容太少" {
		t.Fatalf("策展驳回未留痕: %+v", rejected)
	}

	// 作者补充内容后保存，应回到 pending。
	fill := []map[string]any{}
	status, _ = s.do(t, "PUT", "/api/collections/"+itoa(id), readerToken, map[string]any{
		"title": "会被驳回的策展", "visibility": "public", "items": fill,
	})
	if status != http.StatusOK {
		t.Fatalf("重投失败: %d", status)
	}
	var resubmitted models.Collection
	s.api.DB.First(&resubmitted, id)
	if resubmitted.Status != models.ModerationPending {
		t.Fatalf("被驳回的策展改内容后应回到待审，实际 %q", resubmitted.Status)
	}
	if resubmitted.Reason != "" {
		t.Fatalf("重投后应清掉旧理由，实际 %q", resubmitted.Reason)
	}
}

func contains(haystack, needle string) bool {
	return len(needle) == 0 || indexOf(haystack, needle) >= 0
}

func indexOf(hay, needle string) int {
	for i := 0; i+len(needle) <= len(hay); i++ {
		if hay[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}
