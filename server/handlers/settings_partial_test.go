package handlers_test

import (
	"folio/server/models"
	"net/http"
	"testing"
)

// 第 30 条：设置页拆成三张卡各自保存。分卡提交时只带本卡字段，
// 后端必须把缺省字段视为「这次不改」，不能拿零值覆盖（否则保存登录开关会把站点名清空）。
func TestAdminSettingsPartialUpdateKeepsOtherFields(t *testing.T) {
	s := newTestAPI(t)
	// 设置接口是 SuperAdminOnly：注册的第一个用户即超管，直接用它的令牌。
	adminToken, _ := s.register(t, "setroot")

	// 先完整设置一遍基线。
	if status, _ := s.do(t, "PUT", "/api/admin/settings", adminToken, map[string]any{
		"siteName": "基线名", "siteDesc": "基线描述", "siteOwner": "基线主",
		"ownerGithub": "https://github.com/x",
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
	if setting["ownerGithub"] != "https://github.com/x" || setting["loginCaptcha"] != true {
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
	if setting["siteName"] != "只改名" || setting["ownerGithub"] != "https://github.com/x" {
		t.Fatalf("改站点名时不应动关于我: %v", setting)
	}

	// 站点名仍为空要报错（本卡内部校验不能被指针绕过）。
	if status, _ := s.do(t, "PUT", "/api/admin/settings", adminToken, map[string]any{
		"siteName": "   ",
	}); status != http.StatusBadRequest {
		t.Fatalf("空站点名应 400，实际 %d", status)
	}
}

func TestLegacyAboutNotPublishedOrOverwritten(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "legacyowner")
	_, _ = s.do(t, "PUT", "/api/admin/settings", token, map[string]any{"siteName": "历史站点"})
	var before models.SiteSetting
	if err := s.api.DB.First(&before).Error; err != nil {
		t.Fatal(err)
	}
	before.OwnerEmail = "legacy@example.com"
	before.OwnerBio = "旧自述"
	before.OwnerSince = 2011
	before.AboutNow = []string{"旧资料"}
	if err := s.api.DB.Save(&before).Error; err != nil {
		t.Fatal(err)
	}
	status, reply := s.do(t, "PUT", "/api/admin/settings", token, map[string]any{"ownerGithub": "https://github.com/example", "ownerEmail": "replacement@example.com", "ownerSince": 2000, "aboutNow": []string{"更改"}})
	if status != 200 {
		t.Fatalf("更新失败: %d", status)
	}
	for _, k := range []string{"ownerBio", "ownerEmail", "ownerTwitter", "ownerSince", "aboutNow", "aboutQA", "ownerStatus", "ownerIntro", "aboutMilestones", "nowUpdated"} {
		if _, ok := obj(reply, "settings")[k]; ok {
			t.Errorf("返回已下线设置 %s", k)
		}
	}
	var saved models.SiteSetting
	if err := s.api.DB.First(&saved, before.ID).Error; err != nil || saved.OwnerEmail != before.OwnerEmail || saved.OwnerBio != before.OwnerBio || saved.OwnerSince != before.OwnerSince || len(saved.AboutNow) != 1 || saved.AboutNow[0] != "旧资料" {
		t.Fatalf("历史资料被覆盖 %v", err)
	}
	_, public := s.do(t, "GET", "/api/site", "", nil)
	site := obj(public, "site")
	owner := obj(site, "owner")
	if site["about"] != nil || owner["github"] != "https://github.com/example" || len(owner) != 2 {
		t.Fatal("公开资料范围不符")
	}
}
