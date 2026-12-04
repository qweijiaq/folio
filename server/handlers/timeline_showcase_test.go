package handlers_test

import (
	"net/http"
	"strings"
	"testing"
)

// 版本时间轴是公开接口：响应体绝不能含正文，私密文档必须 404。
func TestTimelineNoContentLeak(t *testing.T) {
	s := newTestAPI(t)
	owner, _ := s.register(t, "timelineowner")

	status, data := s.do(t, "POST", "/api/docs", owner, map[string]any{
		"kind": "article", "title": "时间轴文章", "content": "SECRET_BODY_MARKER 不应泄露", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建失败: %d %v", status, data)
	}
	id := uint(number(obj(data, "doc")["id"]))
	// 再 update 一次产生一条 revision
	status, _ = s.do(t, "PUT", "/api/docs/"+itoa(id), owner, map[string]any{
		"kind": "article", "title": "时间轴文章 改", "content": "SECRET_BODY_MARKER v2", "status": "published",
	})
	if status != http.StatusOK {
		t.Fatalf("更新失败: %d", status)
	}

	status, _, body := s.raw(t, "GET", "/api/docs/"+itoa(id)+"/timeline", "")
	if status != http.StatusOK {
		t.Fatalf("时间轴应 200: %d", status)
	}
	if strings.Contains(body, "SECRET_BODY_MARKER") || strings.Contains(body, `"content"`) {
		t.Fatalf("时间轴泄露了正文: %s", body)
	}
}

func TestTimelineVisibility(t *testing.T) {
	s := newTestAPI(t)
	owner, _ := s.register(t, "timelinevis")
	status, data := s.do(t, "POST", "/api/docs", owner, map[string]any{
		"kind": "doc", "title": "私密时间轴文档", "content": "内容", "status": "published", "private": true,
	})
	if status != http.StatusCreated {
		t.Fatalf("创建失败: %d %v", status, data)
	}
	id := uint(number(obj(data, "doc")["id"]))
	// 匿名访客 404
	status, _, _ = s.raw(t, "GET", "/api/docs/"+itoa(id)+"/timeline", "")
	if status != http.StatusNotFound {
		t.Fatalf("私密文档时间轴应对访客 404，实得 %d", status)
	}
}

func TestTimelineEmpty(t *testing.T) {
	s := newTestAPI(t)
	owner, _ := s.register(t, "timelineempty")
	status, data := s.do(t, "POST", "/api/docs", owner, map[string]any{
		"kind": "article", "title": "无版本文章", "content": "内容", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建失败: %d %v", status, data)
	}
	id := uint(number(obj(data, "doc")["id"]))
	status, payload := s.do(t, "GET", "/api/docs/"+itoa(id)+"/timeline", "", nil)
	if status != http.StatusOK {
		t.Fatalf("应 200: %d", status)
	}
	if len(list(payload, "items")) != 0 {
		t.Fatalf("无 revision 时应返回空列表: %v", payload)
	}
}
