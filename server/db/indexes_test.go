package db

import (
	"path/filepath"
	"testing"

	"folio/server/config"
)

// TestDocumentCompositeIndexes 锁定 §C3：搜索与列表页的常用过滤列必须有复合索引。
// 断言走 sqlite_master（SQLite 的索引清单），并顺带核对索引里的列顺序：
// 等值列（kind/status）在前、排序段（published_at）在后，查询才能吃到索引。
func TestDocumentCompositeIndexes(t *testing.T) {
	cfg := config.Config{
		Secret:   "index-test-secret",
		DBDriver: "sqlite",
		DBPath:   filepath.Join(t.TempDir(), "index-test.db"),
		SiteName: "索引测试站",
	}
	gdb, err := Open(cfg)
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	defer func() {
		if sqlDB, err := gdb.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}()

	var rows []struct {
		Name string
		SQL  string
	}
	if err := gdb.Raw("SELECT name, sql FROM sqlite_master WHERE type = 'index' AND tbl_name = 'documents'").
		Scan(&rows).Error; err != nil {
		t.Fatalf("读取索引清单失败: %v", err)
	}

	byName := map[string]string{}
	for _, row := range rows {
		byName[row.Name] = row.SQL
	}
	want := map[string][]string{
		// 搜索/列表主过滤 + 发布时间排序段。
		"idx_documents_kind_status_published": {"kind", "status", "published_at"},
		// 作者维度的列表。
		"idx_documents_author_status": {"author_id", "status"},
	}
	for name, columns := range want {
		if _, ok := byName[name]; !ok {
			t.Fatalf("缺少索引 %s，现有索引: %v", name, byName)
		}
		// PRAGMA index_info 按 seqno 给出列顺序，用它精确校验"等值列在前"。
		var info []struct {
			Seq  int    `gorm:"column:seqno"`
			Name string `gorm:"column:name"`
		}
		if err := gdb.Raw("PRAGMA index_info(" + name + ")").Scan(&info).Error; err != nil {
			t.Fatalf("读取索引 %s 的列失败: %v", name, err)
		}
		if len(info) != len(columns) {
			t.Fatalf("索引 %s 列数应为 %d，实际 %d", name, len(columns), len(info))
		}
		for i, column := range columns {
			if info[i].Name != column {
				t.Fatalf("索引 %s 第 %d 列应为 %s，实际 %s", name, i+1, column, info[i].Name)
			}
		}
	}

	// 幂等：再跑一次迁移不应报错，也不该重复建索引。
	if err := ensureCompositeIndexes(gdb); err != nil {
		t.Fatalf("重复创建索引应幂等: %v", err)
	}
}
