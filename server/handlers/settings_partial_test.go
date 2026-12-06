package handlers_test

import (
	"net/http"
	"testing"
)

// 第 30 条：设置页拆成四张卡各自保存。分卡提交时只带本卡字段，
// 后端必须把缺省字段视为「这次不改」，不能拿零值覆盖（否则保存登录开关会把站点名清空）。
func TestAdminSettingsPartialUpdateKeepsOtherFields(t *testing.T) {
	s := newTestAPI(t)
	// 设置接口是 SuperAdminOnly：注册的第一个用户即超管，直接用它的令牌。
	adminToken, _ := s.register(t, "setroot")

	// 先完整设置一遍基线。
	if status, _ := s.do(t, "PUT", "/api/admin/settings", adminToken, map[string]any{
		"siteName": "基线名", "siteDesc": "基线描述", "siteOwner": "基线主",
		"ownerBio": "基线一句话", "ownerGithub": "https://github.com/x",
	}); status != http.StatusOK {
		t.Fatalf("首次保存失败: %d", status)
	}

	// 只提交登录卡的一个字段。
	if status, _ := s.do(t, "PUT", "/api/admin/settings", adminToken, map[string]any{
		"loginCaptcha": true,
	}); status != http.StatusOK {
		t.Fatalf("只保存登录卡失败: %d", status)
	}

	status, data := s.do(t, "GET", "/api/admin/settings", adminToken, nil)
	if status != http.StatusOK {
		t.Fatalf("读取设置失败: %d", status)
	}
	setting := obj(data, "settings")
	if setting["siteName"] != "基线名" || setting["siteDesc"] != "基线描述" || setting["siteOwner"] != "基线主" {
		t.Fatalf("只提交登录字段时站点信息被清空: %v", setting)
	}
	if setting["ownerBio"] != "基线一句话" || setting["loginCaptcha"] != true {
		t.Fatalf("部分提交未保留其它字段或登录开关未生效: %v", setting)
	}

	// 只改站点名：关于我字段不能被清空。
	if status, _ := s.do(t, "PUT", "/api/admin/settings", adminToken, map[string]any{
		"siteName": "只改名",
	}); status != http.StatusOK {
		t.Fatalf("只改站点名失败: %d", status)
	}
	_, data = s.do(t, "GET", "/api/admin/settings", adminToken, nil)
	setting = obj(data, "settings")
	if setting["siteName"] != "只改名" || setting["ownerBio"] != "基线一句话" {
		t.Fatalf("改站点名时不应动关于我: %v", setting)
	}

	// 站点名仍为空要报错（本卡内部校验不能被指针绕过）。
	if status, _ := s.do(t, "PUT", "/api/admin/settings", adminToken, map[string]any{
		"siteName": "   ",
	}); status != http.StatusBadRequest {
		t.Fatalf("空站点名应 400，实际 %d", status)
	}
}
