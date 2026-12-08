package handlers_test

import (
	"net/http"
	"testing"

	"folio/server/models"
)

// 回归：某行 external_works.tags 不是合法 JSON 时，作品墙列表不能 500。
//
// 成因：WorkPublish 的 upsert 分支曾用 map[string]any 更新，GORM 的 map 更新
// 不触发 serializer:json，把 []string 写成裸值（如「测试」）。之后任何 Find 该表
// （列表 / 后台 / 全站搜索）都会在反序列化时整批失败 → 整面作品墙 500，
// 且只有存在脏行的那个频道（或全表）挂，其它频道正常。
func TestWorkListToleratesDirtyTags(t *testing.T) {
	s := newTestAPI(t)
	rootToken, _ := s.register(t, "dirtyroot")
	adminToken := s.promoteAdmin(t, rootToken, "dirtystaff")

	// 正常写入一条 trajectory（走正规接口，tags 合法）。
	status, created := s.do(t, "POST", "/api/admin/works", adminToken, map[string]any{
		"channel":   "trajectory",
		"title":     "正常作品",
		"sourceURL": "https://example.com/ok",
		"tags":      []string{"正常"},
	})
	if status != http.StatusCreated {
		t.Fatalf("写入正常作品失败: %d %v", status, created)
	}

	// 直接往库里塞一条 tags 非法 JSON 的脏行，模拟历史 bug 的写入结果。
	dirty := models.ExternalWork{
		Channel:   models.WorkChannelTrajectory,
		Title:     "脏标签作品",
		SourceURL: "https://example.com/dirty",
		Visible:   true,
	}
	if err := s.api.DB.Create(&dirty).Error; err != nil {
		t.Fatalf("建脏行失败: %v", err)
	}
	// serializer:json 会把它写成 "null"；再显式覆盖成裸值，复现真实脏数据。
	if err := s.api.DB.Model(&models.ExternalWork{}).Where("id = ?", dirty.ID).
		UpdateColumn("tags", "测试").Error; err != nil {
		t.Fatalf("写脏 tags 失败: %v", err)
	}

	// 列表（按频道）：必须 200，且两条都在。
	status, list := s.do(t, "GET", "/api/works?channel=trajectory", "", nil)
	if status != http.StatusOK {
		t.Fatalf("脏 tags 时列表应 200，实际 %d %v", status, list)
	}
	items := list["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("应有 2 条作品，实际 %d: %v", len(items), list)
	}

	// 后台列表（不带 channel，全表）同样不能 500。
	if status, _ := s.do(t, "GET", "/api/admin/works", adminToken, nil); status != http.StatusOK {
		t.Fatalf("脏 tags 时后台列表应 200，实际 %d", status)
	}

	// 脏值应被自愈成合法 JSON 数组。
	var fixed models.ExternalWork
	if err := s.api.DB.First(&fixed, dirty.ID).Error; err != nil {
		t.Fatalf("回读脏行失败: %v", err)
	}
	if len(fixed.Tags) != 1 || fixed.Tags[0] != "测试" {
		t.Fatalf("脏 tags 应被修复为 [\"测试\"]，实际 %v", fixed.Tags)
	}
}
