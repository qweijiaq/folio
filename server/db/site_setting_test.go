package db_test

import (
	"path/filepath"
	"testing"

	"folio/server/config"
	"folio/server/db"
	"folio/server/models"
)

func TestEnsureSiteSettingPreservesHistoricalSettings(t *testing.T) {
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
	if setting.OwnerBio != "" || setting.OwnerIntro != "" || len(setting.AboutQA) != 0 {
		t.Fatal("新库不应再填充关于页草稿")
	}
	if err := gdb.Model(&setting).Update("owner_bio", "原简介").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.EnsureSiteSetting(gdb, cfg); err != nil {
		t.Fatal(err)
	}
	var saved models.SiteSetting
	if err := gdb.First(&saved).Error; err != nil || saved.OwnerBio != "原简介" || saved.OwnerIntro != "" {
		t.Fatalf("启动时更改了旧版设置: %v", err)
	}
}
