package db_test

import (
	"path/filepath"
	"testing"

	"folio/server/config"
	"folio/server/db"
	"folio/server/models"
)

// 首次建库必须写入站长自述：首页首屏身份行读的就是 owner.bio，
// 不写这一句，新站首页只剩口号，访客不知道这是谁的花园。
func TestEnsureSiteSettingSeedsOwnerBio(t *testing.T) {
	cfg := config.Config{
		Secret:    "test-secret",
		DBDriver:  "sqlite",
		DBPath:    filepath.Join(t.TempDir(), "seed.db"),
		SiteName:  "测试站",
		SiteDesc:  "测试描述",
		SiteOwner: "tester",
	}
	gdb, err := db.Open(cfg)
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	// 设置行由 EnsureSiteSetting 首次写入（db.Open 只建表）。
	if err := db.EnsureSiteSetting(gdb, cfg); err != nil {
		t.Fatalf("初始化站点设置失败: %v", err)
	}
	var setting models.SiteSetting
	if err := gdb.First(&setting, 1).Error; err != nil {
		t.Fatalf("读取站点设置失败: %v", err)
	}
	if len([]rune(setting.OwnerBio)) == 0 {
		t.Fatal("首次建库应写入站长自述（owner.bio），否则首页身份行整块不显示")
	}
	if setting.OwnerIntro == "" {
		t.Fatal("首次建库应写入关于页长介绍草稿")
	}
}

// 老库升级：已有设置行但 owner_bio 为空时补一次；作者填过就不覆盖。
func TestEnsureSiteSettingBackfillsEmptyOwnerBioOnce(t *testing.T) {
	cfg := config.Config{
		Secret: "test-secret", DBDriver: "sqlite",
		DBPath: filepath.Join(t.TempDir(), "upgrade.db"),
		SiteName: "测试站", SiteDesc: "描述", SiteOwner: "tester",
	}
	gdb, err := db.Open(cfg)
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	if err := db.EnsureSiteSetting(gdb, cfg); err != nil {
		t.Fatalf("初始化站点设置失败: %v", err)
	}
	// 模拟老库：清空 bio，并把关于草稿标记成已写过（避免整段草稿逻辑干扰）。
	if err := gdb.Model(&models.SiteSetting{}).Where("id = ?", 1).
		Updates(map[string]any{"owner_bio": "", "about_seeded": true}).Error; err != nil {
		t.Fatalf("模拟老库失败: %v", err)
	}
	if err := db.EnsureSiteSetting(gdb, cfg); err != nil {
		t.Fatalf("升级补写失败: %v", err)
	}
	var setting models.SiteSetting
	gdb.First(&setting, 1)
	if setting.OwnerBio == "" {
		t.Fatal("老库空 bio 应在升级时补一次")
	}
	// 作者改写后再次启动，不应被覆盖。
	gdb.Model(&models.SiteSetting{}).Where("id = ?", 1).Update("owner_bio", "我自己写的自述")
	if err := db.EnsureSiteSetting(gdb, cfg); err != nil {
		t.Fatalf("再次启动失败: %v", err)
	}
	gdb.First(&setting, 1)
	if setting.OwnerBio != "我自己写的自述" {
		t.Fatalf("作者填过的 bio 不应被覆盖，实际 %q", setting.OwnerBio)
	}
}
