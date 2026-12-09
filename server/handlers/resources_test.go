package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

// TestResourceDocLists 覆盖 faq/reading/report 三个列表接口：只返回各自 kind 的已发布内容，
// 且不出现在文章列表/搜索里（与 B0 收敛测试互补，这里验证“自己列表能看到”）。
func TestResourceDocLists(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "root")
	adminToken := s.promoteAdmin(t, ownerToken, "writer")

	create := func(payload map[string]any) {
		t.Helper()
		if status, out := s.do(t, "POST", "/api/docs", adminToken, payload); status != http.StatusCreated {
			t.Fatalf("创建失败: %d %v", status, out)
		}
	}
	create(map[string]any{"kind": "faq", "title": "如何部署？", "content": "用 go build 即可。", "status": "published"})
	create(map[string]any{"kind": "faq", "title": "草稿问答", "content": "x", "status": "draft"})
	create(map[string]any{"kind": "reading", "title": "《置身事内》", "abstract": "好书", "content": "短评", "tags": []string{"type:book", "rating:5"}, "status": "published"})
	create(map[string]any{"kind": "reading", "title": "《某部电影》", "abstract": "好看", "content": "短评", "tags": []string{"type:movie", "rating:4"}, "status": "published"})
	create(map[string]any{"kind": "report", "title": "2026 年 11 月报告", "content": "正文", "tags": []string{"period:2026-11"}, "status": "published"})
	create(map[string]any{"kind": "report", "title": "2026 年 12 月报告", "content": "正文", "tags": []string{"period:2026-12"}, "status": "published"})

	// FAQ：只 1 条已发布，答案随列表带回。
	_, faq := s.do(t, "GET", "/api/faq", "", nil)
	faqItems := list(faq, "items")
	if len(faqItems) != 1 {
		t.Fatalf("FAQ 应 1 条已发布，实际 %d", len(faqItems))
	}
	if faqItems[0].(map[string]any)["content"] != "用 go build 即可。" {
		t.Fatalf("FAQ 列表应带回答案内容，实际 %v", faqItems[0])
	}

	// Reading：2 条；category=book 过滤后 1 条。
	_, reading := s.do(t, "GET", "/api/reading", "", nil)
	if len(list(reading, "items")) != 2 {
		t.Fatalf("书单应 2 条，实际 %d", len(list(reading, "items")))
	}
	_, books := s.do(t, "GET", "/api/reading?category=book", "", nil)
	if len(list(books, "items")) != 1 {
		t.Fatalf("book 过滤应 1 条，实际 %d", len(list(books, "items")))
	}

	// Reports：按更新序倒序（最近整理的在最前），12 月报告后建后更新，应排在前。
	_, reports := s.do(t, "GET", "/api/reports", "", nil)
	reportItems := list(reports, "items")
	if len(reportItems) != 2 {
		t.Fatalf("报告应 2 条，实际 %d", len(reportItems))
	}
	if reportItems[0].(map[string]any)["title"] != "2026 年 12 月报告" {
		t.Fatalf("报告应按更新序倒序，首条应为 12 月，实际 %v", reportItems[0].(map[string]any)["title"])
	}

	// 反向：这些资源不出现在文章列表（B0 已覆盖，这里再锁一层）。
	_, articles := s.do(t, "GET", "/api/docs?kind=article", "", nil)
	if len(list(articles, "items")) != 0 {
		t.Fatalf("文章列表不应包含任何资源 kind，实际 %d", len(list(articles, "items")))
	}
}

// TestResourceListPagination 锁定 Task 6 的分页下推：报告与书单都按 SQL 分页返回，
// total 与筛选条件同口径，翻页不重叠、不丢数据（此前 ReportList 无 Limit，ReadingList 先截 500 再内存过滤）。
func TestResourceListPagination(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "root")
	adminToken := s.promoteAdmin(t, ownerToken, "writer")

	create := func(payload map[string]any) {
		t.Helper()
		if status, out := s.do(t, "POST", "/api/docs", adminToken, payload); status != http.StatusCreated {
			t.Fatalf("创建失败: %d %v", status, out)
		}
	}
	// 25 份报告：pageSize 20 时第 1 页 20 条、第 2 页 5 条，两页 id 不重叠。
	for i := 0; i < 25; i++ {
		create(map[string]any{
			"kind": "report", "title": "报告 " + strconv.Itoa(i), "content": "正文",
			"tags": []string{"period:2026-01"}, "status": "published",
		})
	}
	// 25 条书单：15 本 + 10 部电影，用来验证 category 过滤后 total 与 items 一致。
	for i := 0; i < 15; i++ {
		create(map[string]any{
			"kind": "reading", "title": "书 " + strconv.Itoa(i), "abstract": "摘要", "content": "短评",
			"tags": []string{"type:book", "rating:4"}, "status": "published",
		})
	}
	for i := 0; i < 10; i++ {
		create(map[string]any{
			"kind": "reading", "title": "电影 " + strconv.Itoa(i), "abstract": "摘要", "content": "短评",
			"tags": []string{"type:movie", "rating:4"}, "status": "published",
		})
	}

	idsOf := func(data map[string]any) map[uint]bool {
		ids := map[uint]bool{}
		for _, item := range list(data, "items") {
			ids[uint(number(item.(map[string]any)["id"]))] = true
		}
		return ids
	}

	// 报告：total 反映全量，两页各自条数正确且不重叠。
	status, page1 := s.do(t, "GET", "/api/reports?page=1&pageSize=20", "", nil)
	if status != http.StatusOK {
		t.Fatalf("报告第 1 页失败: %d %v", status, page1)
	}
	if got := int(number(page1["total"])); got != 25 {
		t.Fatalf("报告 total 应为 25，实际 %d", got)
	}
	if got := len(list(page1, "items")); got != 20 {
		t.Fatalf("报告第 1 页应为 20 条，实际 %d", got)
	}
	_, page2 := s.do(t, "GET", "/api/reports?page=2&pageSize=20", "", nil)
	if got := len(list(page2, "items")); got != 5 {
		t.Fatalf("报告第 2 页应为 5 条，实际 %d", got)
	}
	if got := int(number(page2["total"])); got != 25 {
		t.Fatalf("报告第 2 页 total 应同为 25，实际 %d", got)
	}
	if got := int(number(page2["page"])); got != 2 {
		t.Fatalf("报告第 2 页 page 应为 2，实际 %d", got)
	}
	for id := range idsOf(page1) {
		if idsOf(page2)[id] {
			t.Fatalf("报告两页出现重复条目 %d", id)
		}
	}

	// 书单：不带筛选 25 条；category=movie 时 total 与当页条数一致（10 条全在 1 页内）。
	_, all := s.do(t, "GET", "/api/reading?page=1&pageSize=20", "", nil)
	if got := int(number(all["total"])); got != 25 {
		t.Fatalf("书单 total 应为 25，实际 %d", got)
	}
	if got := len(list(all, "items")); got != 20 {
		t.Fatalf("书单第 1 页应为 20 条，实际 %d", got)
	}
	_, movies := s.do(t, "GET", "/api/reading?category=movie&page=1&pageSize=20", "", nil)
	if got := int(number(movies["total"])); got != 10 {
		t.Fatalf("电影 total 应为 10，实际 %d", got)
	}
	if got := len(list(movies, "items")); got != 10 {
		t.Fatalf("电影第 1 页应为 10 条，实际 %d", got)
	}
	// 过滤后的 total 必须和逐条分类统计一致，避免「total 只算 500 内」那类偏差。
	bookCount := 0
	for _, item := range list(all, "items") {
		for _, tag := range item.(map[string]any)["tags"].([]any) {
			if tag == "type:book" {
				bookCount++
			}
		}
	}
	_, books := s.do(t, "GET", "/api/reading?category=book&page=2&pageSize=10", "", nil)
	if got := int(number(books["total"])); got != 15 {
		t.Fatalf("书 total 应为 15，实际 %d", got)
	}
	// pageSize=10 的第 2 页应剩 5 条，且都属于 book。
	bookItems := list(books, "items")
	if len(bookItems) != 5 {
		t.Fatalf("书第 2 页应为 5 条，实际 %d", len(bookItems))
	}
	for _, item := range bookItems {
		found := false
		for _, tag := range item.(map[string]any)["tags"].([]any) {
			if tag == "type:book" {
				found = true
			}
		}
		if !found {
			t.Fatalf("category=book 过滤后出现非书条目: %v", item)
		}
	}
	if bookCount == 0 {
		t.Fatalf("第 1 页应至少含一本 type:book 的条目")
	}
}

// TestResourceKindPathRedirect 锁定访问边界：/articles/<id> 只服务文章，/docs/<id> 只服务文档。
// 问答/书单/报告没有单篇页，手改 URL 或旧外链落到 /articles/:id 时必须 302 回各自列表页，
// 而不是把同一篇内容当文章再发一份 HTML（重复收录 + 错误样式渲染）。
func TestResourceKindPathRedirect(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "root")
	adminToken := s.promoteAdmin(t, ownerToken, "writer")
	engine := seoTestEngine(t, s)

	create := func(kind string) uint {
		t.Helper()
		status, out := s.do(t, "POST", "/api/docs", adminToken, map[string]any{
			"kind": kind, "title": kind + " 内容", "content": "正文", "status": "published",
		})
		if status != http.StatusCreated {
			t.Fatalf("建 %s 失败: %d %v", kind, status, out)
		}
		return uint(number(obj(out, "doc")["id"]))
	}
	faqID := create("faq")
	readingID := create("reading")
	reportID := create("report")
	docID := create("doc")
	articleID := create("article")

	cases := []struct {
		path     string
		wantCode int
		wantLoc  string
	}{
		{"/articles/" + itoa(faqID), http.StatusFound, "/search"},
		{"/articles/" + itoa(readingID), http.StatusFound, "/reading"},
		{"/articles/" + itoa(reportID), http.StatusFound, "/reports"},
		{"/articles/" + itoa(docID), http.StatusFound, "/docs/" + itoa(docID)},
		{"/articles/" + itoa(articleID), http.StatusOK, ""},
		{"/docs/" + itoa(articleID), http.StatusFound, "/articles/" + itoa(articleID)},
		{"/docs/" + itoa(faqID), http.StatusFound, "/search"},
		{"/docs/" + itoa(docID), http.StatusOK, ""},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", tc.path, nil)
		req.Host = "example.com"
		engine.ServeHTTP(rec, req)
		if rec.Code != tc.wantCode {
			t.Errorf("%s 应返回 %d，实际 %d", tc.path, tc.wantCode, rec.Code)
			continue
		}
		if tc.wantLoc != "" && rec.Header().Get("Location") != tc.wantLoc {
			t.Errorf("%s 应跳到 %s，实际 %q", tc.path, tc.wantLoc, rec.Header().Get("Location"))
		}
	}
}
