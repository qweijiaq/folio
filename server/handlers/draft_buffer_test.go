package handlers_test

import (
	"net/http"
	"testing"
	"time"

	"folio/server/models"
)

// 第 21 条：已发布内容再编辑，保存默认只写改稿缓冲，线上正文不变；
// 点「更新并发布」才落地，并清空缓冲。另有版本冲突检测，避免覆盖别人的修改。
func TestPublishedEditUsesDraftBuffer(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "draftowner")
	status, created := s.do(t, "POST", "/api/docs", token, map[string]any{
		"kind": "article", "title": "线上标题", "content": "线上正文", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("发布失败: %d", status)
	}
	id := uint(number(obj(created, "doc")["id"]))

	// 只写缓冲：线上正文保持不变。
	status, res := s.do(t, "PUT", "/api/docs/"+itoa(id), token, map[string]any{
		"title": "改稿标题", "content": "改稿正文", "status": "published", "draftOnly": true,
	})
	if status != http.StatusOK || res["draftSaved"] != true {
		t.Fatalf("只写缓冲失败: %d %v", status, res)
	}
	status, public := s.do(t, "GET", "/api/docs/"+itoa(id), "", nil)
	if status != http.StatusOK {
		t.Fatalf("读取线上失败: %d", status)
	}
	if public["doc"].(map[string]any)["title"] != "线上标题" || public["doc"].(map[string]any)["content"] != "线上正文" {
		t.Fatalf("只写缓冲时线上正文被改动: %v", public["doc"])
	}

	// 编辑接口返回缓冲内容，供编辑器回填。
	_, edit := s.do(t, "GET", "/api/docs/"+itoa(id)+"/edit", token, nil)
	doc := edit["doc"].(map[string]any)
	if doc["draftTitle"] != "改稿标题" || doc["draftContent"] != "改稿正文" || doc["draftUpdatedAt"] == nil {
		t.Fatalf("编辑接口未带回改稿缓冲: %v", doc)
	}

	// 正式更新并发布：缓冲落地，且被清空。
	status, _ = s.do(t, "PUT", "/api/docs/"+itoa(id), token, map[string]any{
		"title": "改稿标题", "content": "改稿正文", "status": "published",
	})
	if status != http.StatusOK {
		t.Fatalf("更新发布失败: %d", status)
	}
	_, edit2 := s.do(t, "GET", "/api/docs/"+itoa(id)+"/edit", token, nil)
	doc2 := edit2["doc"].(map[string]any)
	if doc2["title"] != "改稿标题" || doc2["content"] != "改稿正文" {
		t.Fatalf("更新后线上应为改稿内容: %v", doc2)
	}
	if doc2["draftUpdatedAt"] != nil {
		t.Fatalf("落地后应清空缓冲，实际仍有 draftUpdatedAt=%v", doc2["draftUpdatedAt"])
	}
}

// 版本冲突：两个编辑者都基于同一版本编辑，后提交者拿到 409 而不是静默覆盖。
func TestPublishedEditRejectsStaleUpdate(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "conflictowner")
	status, created := s.do(t, "POST", "/api/docs", token, map[string]any{
		"kind": "article", "title": "并发编辑", "content": "初版", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("发布失败: %d", status)
	}
	id := uint(number(obj(created, "doc")["id"]))
	// 创建响应里的 updatedAt 可能是零值；从编辑接口取真实版本时间做基线。
	_, firstEdit := s.do(t, "GET", "/api/docs/"+itoa(id)+"/edit", token, nil)
	stale := firstEdit["doc"].(map[string]any)["updatedAt"].(string)

	// 第一个编辑基于当前版本更新成功。
	if status, _ := s.do(t, "PUT", "/api/docs/"+itoa(id), token, map[string]any{
		"title": "第一人改", "content": "来自第一人", "status": "published", "expectedUpdatedAt": stale,
	}); status != http.StatusOK {
		t.Fatalf("第一次更新应成功: %d", status)
	}
	// 直接把库里的 updated_at 推后一分钟，模拟"别人已经保存"，
	// 避免依赖真实耗时导致秒级精度下漏判（测试要确定性）。
	if err := s.api.DB.Model(&models.Document{}).Where("id = ?", id).
		UpdateColumn("updated_at", time.Now().Add(time.Minute)).Error; err != nil {
		t.Fatalf("推进时间戳失败: %v", err)
	}
	// 第二个编辑仍带着旧版本提交：必须 409。
	status, res := s.do(t, "PUT", "/api/docs/"+itoa(id), token, map[string]any{
		"title": "第二人改", "content": "来自第二人", "status": "published", "expectedUpdatedAt": stale,
	})
	if status != http.StatusConflict || res["conflict"] != true {
		t.Fatalf("过期版本应 409 冲突，实际 %d %v", status, res)
	}
	// 线上仍是第一人的版本。
	_, cur := s.do(t, "GET", "/api/docs/"+itoa(id), "", nil)
	if cur["doc"].(map[string]any)["content"] != "来自第一人" {
		t.Fatalf("冲突提交不应覆盖已有更新: %v", cur["doc"])
	}
}
