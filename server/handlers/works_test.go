package handlers_test

import (
	"net/http"
	"testing"
)

// 外链作品：公开列表只回 visible，按频道过滤；非 staff 不能管理。
func TestExternalWorkLifecycle(t *testing.T) {
	s := newTestAPI(t)
	rootToken, _ := s.register(t, "workroot")
	adminToken := s.promoteAdmin(t, rootToken, "workstaff")
	readerToken, _ := s.register(t, "workreader")

	// 读者不能新增：仓外链接只能 staff 维护。
	if status, _ := s.do(t, "POST", "/api/admin/works", readerToken, map[string]any{
		"channel": "trajectory", "title": "x", "sourceURL": "https://example.com/a",
	}); status != http.StatusForbidden {
		t.Fatalf("读者新增作品应 403，实际 %d", status)
	}

	status, created := s.do(t, "POST", "/api/admin/works", adminToken, map[string]any{
		"channel":   "trajectory",
		"title":     "一个人的十年",
		"summary":   "从时间的切片里看一个人怎么长出来。",
		"sourceURL": "https://cdn.example.com/trajectory/1/index.html",
		"coverURL":  "https://cdn.example.com/trajectory/1/og.png",
		"origin":    "长文图解",
	})
	if status != http.StatusCreated {
		t.Fatalf("新增作品失败: %d %v", status, created)
	}
	workID := uint(number(obj(created, "work")["id"]))

	// 非法协议必须被拒。
	if status, _ := s.do(t, "POST", "/api/admin/works", adminToken, map[string]any{
		"channel": "watch", "title": "x", "sourceURL": "javascript:alert(1)",
	}); status != http.StatusBadRequest {
		t.Fatalf("javascript: 外链应 400，实际 %d", status)
	}

	// 公开列表：按频道过滤，读得到。
	status, list := s.do(t, "GET", "/api/works?channel=trajectory", "", nil)
	if status != http.StatusOK || len(list["items"].([]any)) != 1 {
		t.Fatalf("公开列表应有 1 条: %d %v", status, list)
	}
	if _, other := s.do(t, "GET", "/api/works?channel=watch", "", nil); len(other["items"].([]any)) != 0 {
		t.Fatalf("watch 频道不应出现 trajectory 作品: %v", other)
	}

	// 隐藏后公开列表消失，后台仍可见。
	if status, _ := s.do(t, "PUT", "/api/admin/works/"+itoa(workID), adminToken, map[string]any{"visible": false}); status != http.StatusOK {
		t.Fatalf("隐藏作品失败: %d", status)
	}
	if _, hidden := s.do(t, "GET", "/api/works?channel=trajectory", "", nil); len(hidden["items"].([]any)) != 0 {
		t.Fatalf("隐藏后公开列表应为空: %v", hidden)
	}
	if _, adminList := s.do(t, "GET", "/api/admin/works", adminToken, nil); len(adminList["items"].([]any)) != 1 {
		t.Fatalf("后台列表应保留隐藏项: %v", adminList)
	}
}

// 推送入口幂等：同一 dedupeKey 重复推送只更新，不新建。
func TestWorkPublishIsIdempotent(t *testing.T) {
	s := newTestAPI(t)
	rootToken, _ := s.register(t, "pubroot")
	adminToken := s.promoteAdmin(t, rootToken, "pubstaff")

	payload := map[string]any{
		"channel":   "watch",
		"title":     "一场关于耐心的对谈",
		"summary":   "把两小时视频读成十分钟。",
		"sourceURL": "https://cdn.example.com/report/7/index.html",
		"origin":    "B站 · 某访谈",
		"dedupeKey": "report:7",
	}
	status, first := s.do(t, "POST", "/api/admin/works-publish", adminToken, payload)
	if status != http.StatusCreated || first["created"] != true {
		t.Fatalf("首次推送应创建: %d %v", status, first)
	}
	payload["title"] = "改过的标题"
	status, second := s.do(t, "POST", "/api/admin/works-publish", adminToken, payload)
	if status != http.StatusOK || second["updated"] != true {
		t.Fatalf("重复推送应更新: %d %v", status, second)
	}
	_, list := s.do(t, "GET", "/api/admin/works", adminToken, nil)
	if len(list["items"].([]any)) != 1 {
		t.Fatalf("幂等推送不应产生多张卡: %v", list)
	}
	if got := list["items"].([]any)[0].(map[string]any)["title"]; got != "改过的标题" {
		t.Fatalf("重复推送应更新标题，实际 %v", got)
	}
}
