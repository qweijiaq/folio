package handlers_test

import (
	"net/http"
	"testing"
)

// TestAdminAIFeedbackList 覆盖「AI 反馈只进不出」的补口：
// 分页列表带反馈者昵称、helpful=false 过滤、汇总计数与 provider 分组，权限不足 403。
func TestAdminAIFeedbackList(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, ownerID := s.register(t, "fbowner")
	adminToken := s.promoteAdmin(t, ownerToken, "fbwriter")
	readerToken, readerID := s.register(t, "fbreader")

	// 两条反馈：一条有用（deepseek），一条无用（openai），分别来自两个用户。
	if status, out := s.do(t, "POST", "/api/ai/feedback", readerToken, map[string]any{
		"provider": "deepseek", "model": "deepseek-chat",
		"question": "怎么发布文章？", "answer": "写作页点发布。", "helpful": true,
	}); status != http.StatusOK {
		t.Fatalf("写入有用反馈失败: %d %v", status, out)
	}
	if status, out := s.do(t, "POST", "/api/ai/feedback", ownerToken, map[string]any{
		"provider": "openai", "model": "gpt-5",
		"question": "如何备份站点？", "answer": "导出 zip。", "helpful": false,
	}); status != http.StatusOK {
		t.Fatalf("写入无用反馈失败: %d %v", status, out)
	}

	// 列表：total=2，按 id 倒序，带反馈者昵称。
	status, listing := s.do(t, "GET", "/api/admin/ai-feedback", adminToken, nil)
	if status != http.StatusOK {
		t.Fatalf("读反馈列表失败: %d %v", status, listing)
	}
	items := list(listing, "items")
	if len(items) != 2 || number(listing["total"]) != 2 {
		t.Fatalf("反馈列表应为 2 条, 实际 %d (total=%v)", len(items), listing["total"])
	}
	first := items[0].(map[string]any)
	if first["provider"] != "openai" || first["nickname"] != "fbowner" || first["username"] != "fbowner" {
		t.Fatalf("首条应是最新的 openai 反馈且带昵称, 实际 %v", first)
	}

	// 汇总：总数 2、有用 1、无用 1、有用率 0.5，按 provider 分组各 1。
	summary := obj(listing, "summary")
	if number(summary["total"]) != 2 || number(summary["helpful"]) != 1 || number(summary["unhelpful"]) != 1 {
		t.Fatalf("汇总计数不正确: %v", summary)
	}
	if rate := number(summary["helpfulRate"]); rate < 0.49 || rate > 0.51 {
		t.Fatalf("有用率应为 0.5, 实际 %v", rate)
	}
	groups := summary["byProvider"].([]any)
	if len(groups) != 2 {
		t.Fatalf("provider 分组应为 2 组, 实际 %d (%v)", len(groups), groups)
	}
	seen := map[string]bool{}
	for _, raw := range groups {
		group := raw.(map[string]any)
		seen[group["provider"].(string)] = true
		if number(group["total"]) != 1 {
			t.Fatalf("每组应各 1 条, 实际 %v", group)
		}
	}
	if !seen["deepseek"] || !seen["openai"] {
		t.Fatalf("provider 分组缺少预期值: %v", seen)
	}

	// helpful=false 过滤：只回无用那 1 条。
	status, unhelpful := s.do(t, "GET", "/api/admin/ai-feedback?helpful=false", adminToken, nil)
	if status != http.StatusOK || number(unhelpful["total"]) != 1 {
		t.Fatalf("只看无用应 1 条, 实际 %d %v", status, unhelpful["total"])
	}
	only := list(unhelpful, "items")
	if len(only) != 1 || only[0].(map[string]any)["helpful"] != false {
		t.Fatalf("过滤结果应全部是无用反馈: %v", only)
	}
	// 汇总不受列表过滤影响，仍是全量口径。
	if number(obj(unhelpful, "summary")["total"]) != 2 {
		t.Fatalf("汇总应保持全量 2 条, 实际 %v", obj(unhelpful, "summary")["total"])
	}

	// helpful=true 过滤：只回有用那 1 条。
	status, helpfulOnly := s.do(t, "GET", "/api/admin/ai-feedback?helpful=true", adminToken, nil)
	if status != http.StatusOK || number(helpfulOnly["total"]) != 1 {
		t.Fatalf("只看有用应 1 条, 实际 %d %v", status, helpfulOnly["total"])
	}

	// 非法过滤值直接 400，不静默忽略。
	if status, _ := s.do(t, "GET", "/api/admin/ai-feedback?helpful=maybe", adminToken, nil); status != http.StatusBadRequest {
		t.Fatalf("非法 helpful 应 400, 实际 %d", status)
	}

	// 普通读者 403。
	if status, _ := s.do(t, "GET", "/api/admin/ai-feedback", readerToken, nil); status != http.StatusForbidden {
		t.Fatalf("普通用户读反馈列表应 403, 实际 %d", status)
	}
	// 未登录同样被挡。
	if status, _ := s.do(t, "GET", "/api/admin/ai-feedback", "", nil); status != http.StatusUnauthorized {
		t.Fatalf("匿名读反馈列表应 401, 实际 %d", status)
	}

	// 长问答：列表给全文（写入时已截到 500/800），另给折叠态摘要。
	longQuestion := ""
	for i := 0; i < 300; i++ {
		longQuestion += "问"
	}
	if status, _ := s.do(t, "POST", "/api/ai/feedback", adminToken, map[string]any{
		"provider": "deepseek", "model": "deepseek-chat",
		"question": longQuestion, "answer": longQuestion, "helpful": true,
	}); status != http.StatusOK {
		t.Fatalf("写入长反馈失败: %d", status)
	}
	status, paged := s.do(t, "GET", "/api/admin/ai-feedback?page=1&pageSize=1", adminToken, nil)
	if status != http.StatusOK {
		t.Fatalf("分页读反馈失败: %d", status)
	}
	if len(list(paged, "items")) != 1 || number(paged["pageSize"]) != 1 || number(paged["total"]) != 3 {
		t.Fatalf("分页参数未生效: %v", paged)
	}
	latest := list(paged, "items")[0].(map[string]any)
	full, _ := latest["question"].(string)
	excerpt, _ := latest["questionExcerpt"].(string)
	if len([]rune(full)) <= len([]rune(excerpt)) {
		t.Fatalf("question 应为可展开全文，比摘要长: full=%d excerpt=%d", len([]rune(full)), len([]rune(excerpt)))
	}
	if len([]rune(full)) != 300 {
		t.Fatalf("300 字提问应完整保留（写入上限 500），实际 %d", len([]rune(full)))
	}

	_ = ownerID
	_ = readerID
}
