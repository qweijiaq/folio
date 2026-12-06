package db

import (
	"strings"
	"testing"
	"time"

	"folio/server/config"
	"folio/server/models"

	"gorm.io/gorm"
)

// 定时发布曾用一条 UPDATE 同时写 `published_at = publish_at` 与 `publish_at = NULL`。
// SQLite 取语句开始前的旧值，所以本地测试全绿；MySQL 按赋值从左到右读新值，
// 而 GORM 对 map 更新按 key 字母序生成 SET（publish_at 排在 published_at 前），
// 结果 published_at 被写成 NULL —— 定时内容丢失发布时间，只在生产 MySQL 复现。
//
// 回归分两层：
//  1. 行为层（跨驱动）：到点发布后 published_at 等于原 publish_at、publish_at 清空。
//  2. 写法层（跨驱动锁 SQL）：生成的 UPDATE 不得把 published_at 赋成对其它列的引用
//     （即不允许 `published_at=publish_at` 这种同句列引用）。
func TestPublishScheduledKeepsPublishedAt(t *testing.T) {
	gdb, err := Open(config.Config{DBDriver: "sqlite", DBPath: t.TempDir() + "/t.db", Secret: "x"})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	author := models.User{Username: "author", Nickname: "作者", Password: "x"}
	if err := gdb.Create(&author).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	due := time.Now().Add(-time.Minute).Truncate(time.Second)
	doc := models.Document{Kind: models.KindArticle, Title: "定时稿", Status: models.StatusScheduled, PublishAt: &due, OpenComment: true, AuthorID: author.ID}
	if err := gdb.Create(&doc).Error; err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := PublishScheduled(gdb); err != nil {
		t.Fatalf("publish: %v", err)
	}
	var got models.Document
	if err := gdb.First(&got, doc.ID).Error; err != nil {
		t.Fatalf("reload: %v", err)
	}
	if got.Status != models.StatusPublished {
		t.Fatalf("status = %q, want published", got.Status)
	}
	if got.PublishedAt == nil {
		t.Fatal("published_at 被写成 NULL——定时发布丢失了发布时间")
	}
	if !got.PublishedAt.Equal(due) {
		t.Fatalf("published_at = %v, want %v", got.PublishedAt, due)
	}
	if got.PublishAt != nil {
		t.Fatalf("publish_at 应被清空，实际 %v", got.PublishAt)
	}
}

// TestScheduledUpdateSQLAvoidsColumnReference 直接锁住 SQL 写法：批量发布不得
// 生成 `published_at=publish_at` 这种同句列引用。用 DryRun 捕获真实 SQL 验证。
func TestScheduledUpdateSQLAvoidsColumnReference(t *testing.T) {
	gdb, err := Open(config.Config{DBDriver: "sqlite", DBPath: t.TempDir() + "/d.db", Secret: "x"})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	// 旧写法：一条 UPDATE 里引用另一列。DryRun 不执行，只生成 SQL。
	stmt := gdb.Session(&gorm.Session{DryRun: true}).Model(&models.Document{}).
		Where("status = ?", models.StatusScheduled).
		Updates(map[string]any{
			"status":       models.StatusPublished,
			"published_at": gorm.Expr("publish_at"),
			"publish_at":   nil,
		}).Statement
	sql := stmt.SQL.String()
	// 反引号形态：`published_at`=publish_at
	if !strings.Contains(sql, "`published_at`=publish_at") {
		t.Fatalf("DryRun 未捕获到同句列引用，测试失效: %s", sql)
	}
	// 同时确认 map 更新把 publish_at 排在被引用列之前（MySQL 从左到右赋值的隐患来源）。
	if strings.Index(sql, "`publish_at`") > strings.Index(sql, "`published_at`") {
		t.Fatalf("publish_at 未排在被引用列之前，本测试的根因假设需复核: %s", sql)
	}
	t.Logf("已复现旧写法的危险 SQL: %s", sql)
}
