package handlers_test

import (
	"net/http"
	"testing"
)

// breakTable 把表临时改名，让后续查询必然失败，用于验证"读失败必须报错"。
// 返回恢复函数，务必 defer 调用，否则同一测试库的后续断言会连锁失败。
func (s *testAPI) breakTable(t *testing.T, table string) func() {
	t.Helper()
	backup := table + "_broken"
	if err := s.api.DB.Exec("ALTER TABLE " + table + " RENAME TO " + backup).Error; err != nil {
		t.Fatalf("改名 %s 失败: %v", table, err)
	}
	restored := false
	return func() {
		if restored {
			return
		}
		restored = true
		if err := s.api.DB.Exec("ALTER TABLE " + backup + " RENAME TO " + table).Error; err != nil {
			t.Fatalf("恢复 %s 失败: %v", table, err)
		}
	}
}

// TestNotificationsListDBFailureReturns500 覆盖 A2(a)：通知列表读失败
// 不能静默返回空列表，否则用户会以为"没有人找我"。
func TestNotificationsListDBFailureReturns500(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "notifdb")

	restore := s.breakTable(t, "notifications")
	status, body := s.do(t, "GET", "/api/notifications", token, nil)
	restore()
	if status != http.StatusInternalServerError {
		t.Fatalf("通知列表读失败应返回 500，实际 %d %v", status, body)
	}
	if msg, _ := body["error"].(string); msg != "读取失败" {
		t.Fatalf("错误文案应为「读取失败」，实际 %q", msg)
	}
}

// TestDocTreeDBFailureReturns500 覆盖 A2(a) 的 docs.go 分支。
func TestDocTreeDBFailureReturns500(t *testing.T) {
	s := newTestAPI(t)

	restore := s.breakTable(t, "documents")
	status, body := s.do(t, "GET", "/api/doc-tree", "", nil)
	restore()
	if status != http.StatusInternalServerError {
		t.Fatalf("知识树读失败应返回 500，实际 %d %v", status, body)
	}
}

// TestRSSFeedDBFailureReturns500 覆盖 A2(a) 的 RSS 分支：
// 读失败不能吐一个"合法但空"的 feed。
func TestRSSFeedDBFailureReturns500(t *testing.T) {
	s := newTestAPI(t)

	restore := s.breakTable(t, "documents")
	status, _, _ := s.raw(t, "GET", "/feed.xml", "")
	restore()
	if status != http.StatusInternalServerError {
		t.Fatalf("RSS 读失败应返回 500，实际 %d", status)
	}
}

// TestAISearchFailureReturns502 覆盖 A2(b)：检索层故障必须是 502，
// 不能落进"站内资料里没有"的分支。
func TestAISearchFailureReturns502(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "retrievalfail")

	restore := s.breakTable(t, "documents")
	status, body := s.do(t, "POST", "/api/ai/ask", token, map[string]string{
		"question": "知识库怎么整理？", "apiKey": "user-secret-key", "model": "claude-sonnet-5-5",
	})
	restore()
	if status != http.StatusBadGateway {
		t.Fatalf("检索失败应返回 502，实际 %d %v", status, body)
	}
	if msg, _ := body["error"].(string); msg != "检索暂时不可用，请稍后重试" {
		t.Fatalf("文案应为「检索暂时不可用，请稍后重试」，实际 %q", msg)
	}
}

// TestSessionQueryErrorReturns503 覆盖 A2(c)：会话查询出错是 DB 抖动，
// 必须回 503 + transient，而不是让前端把用户登出。
func TestSessionQueryErrorReturns503(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "sessiondb")

	restore := s.breakTable(t, "user_sessions")
	status, body := s.do(t, "GET", "/api/me", token, nil)
	restore()
	if status != http.StatusServiceUnavailable {
		t.Fatalf("会话查询失败应返回 503，实际 %d %v", status, body)
	}
	if body["transient"] != true {
		t.Fatalf("503 响应体应带 transient=true，实际 %v", body)
	}
}

// TestSessionRevokedIsStill401 守住 A2(c) 的另一半：真的没有会话行
// 仍然必须是 401，不能被 503 分支吞掉。
func TestSessionRevokedIsStill401(t *testing.T) {
	s := newTestAPI(t)
	token, userID := s.register(t, "sessionrevoked")
	if err := s.api.DB.Exec("DELETE FROM user_sessions WHERE user_id = ?", userID).Error; err != nil {
		t.Fatalf("删除会话行失败: %v", err)
	}
	status, body := s.do(t, "GET", "/api/me", token, nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("会话行不存在应返回 401，实际 %d %v", status, body)
	}
}
