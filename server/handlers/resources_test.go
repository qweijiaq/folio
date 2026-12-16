package handlers_test

import (
	"folio/server/models"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResourceDocLists(t *testing.T) {
	s := newTestAPI(t)
	_, ownerID := s.register(t, "root")
	legacyFAQ(t, s, ownerID, "如何部署？", "用 go build 即可。", "published")
	legacyFAQ(t, s, ownerID, "草稿问答", "x", "draft")

	if code, _, _ := s.raw(t, "GET", "/api/faq", ""); code != 404 {
		t.Fatal(code)
	}
	_, docs := s.do(t, "GET", "/api/docs?kind=doc", "", nil)
	if len(list(docs, "items")) != 1 {
		t.Fatal(docs)
	}
	// 反向：这些资源不出现在文章列表（B0 已覆盖，这里再锁一层）。
	_, articles := s.do(t, "GET", "/api/docs?kind=article", "", nil)
	if len(list(articles, "items")) != 0 {
		t.Fatalf("文章列表不应包含任何资源 kind，实际 %d", len(list(articles, "items")))
	}
}

// TestResourceKindPathRedirect 锁定访问边界：/articles/<id> 只服务文章，/docs/<id> 只服务文档。
func TestResourceKindPathRedirect(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, ownerID := s.register(t, "root")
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
	faqID := legacyFAQ(t, s, ownerID, "faq 内容", "正文", "published")
	docID := create("doc")
	articleID := create("article")

	cases := []struct {
		path     string
		wantCode int
		wantLoc  string
	}{
		{"/articles/" + itoa(faqID), http.StatusFound, "/docs/" + itoa(faqID)},
		{"/articles/" + itoa(docID), http.StatusFound, "/docs/" + itoa(docID)},
		{"/articles/" + itoa(articleID), http.StatusOK, ""},
		{"/docs/" + itoa(articleID), http.StatusFound, "/articles/" + itoa(articleID)},
		{"/docs/" + itoa(faqID), http.StatusOK, ""},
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

// 下线数据只通过历史库夹具写入，仍须支持备份和账户清理。
func legacyRow(t *testing.T, s *testAPI, row any) {
	t.Helper()
	if err := s.api.DB.Create(row).Error; err != nil {
		t.Fatal(err)
	}
}

func TestRetiredRoutes(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "retired")
	for _, path := range []string{"media", "works", "shouts", "questions", "collections", "reports", "reading", "admin/works", "admin/works-publish", "admin/moderation/shouts", "admin/moderation/questions", "admin/moderation/collections"} {
		for _, method := range []string{"GET", "POST"} {
			status, _, _ := s.raw(t, method, "/api/"+path, token)
			if status != http.StatusNotFound {
				t.Errorf("%s %s: %d", method, path, status)
			}
		}
	}
	for _, kind := range []string{"reading", "report"} {
		if st, _ := s.do(t, "POST", "/api/docs", token, map[string]any{"kind": kind, "title": "已归档", "content": "历史内容"}); st != http.StatusBadRequest {
			t.Errorf("%s: %d", kind, st)
		}
	}
}

func TestArchivedDocumentsStayOutOfActiveViews(t *testing.T) {
	s := newTestAPI(t)
	token, userID := s.register(t, "archiveowner")
	const title = "archivedTitle42"
	for _, kind := range []string{models.KindReading, models.KindReport} {
		doc := models.Document{Kind: kind, Title: title, Status: models.StatusPublished, AuthorID: userID, Content: title, DedupeKey: kind}
		legacyRow(t, s, &doc)
		path := "/api/docs/" + itoa(doc.ID)
		for _, method := range []string{"GET", "PUT", "DELETE"} {
			if code, _, _ := s.raw(t, method, path, token); code != http.StatusNotFound {
				t.Errorf("%s %s: %d", method, path, code)
			}
		}
		if code, _ := s.do(t, "POST", "/api/docs", token, map[string]any{"kind": "article", "title": "新标题", "content": "覆盖", "dedupe": kind}); code != http.StatusConflict {
			t.Errorf("归档发布标识被复用: %d", code)
		}
	}
	for _, path := range []string{"/api/doc-links", "/api/admin/docs", "/api/search?q=" + title, "/api/search/all?q=" + title} {
		code, _, body := s.raw(t, "GET", path, token)
		if code != http.StatusOK || strings.Contains(body, title) {
			t.Errorf("%s: %d %s", path, code, body)
		}
	}
}
