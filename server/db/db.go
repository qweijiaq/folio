package db

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"folio/server/config"
	"folio/server/models"

	"github.com/glebarez/sqlite"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Open 根据配置选择 MySQL、进程内 SQLite 或文件 SQLite，并执行迁移。
func Open(cfg config.Config) (*gorm.DB, error) {
	switch cfg.DBDriver {
	case "mysql":
		return openMySQL(cfg)
	case "memory":
		return openMemory()
	default:
		return openSQLite(cfg.DBPath)
	}
}

// migrate 执行数据库自动迁移并补齐默认数据。
func migrate(gdb *gorm.DB) error {
	if err := gdb.AutoMigrate(
		&models.User{},
		&models.UserSession{},
		&models.Category{},
		&models.Document{},
		&models.DocumentRevision{},
		&models.DocReference{},
		&models.Series{},
		&models.Project{},
		&models.ExternalWork{},
		&models.Like{},
		&models.FavoriteFolder{},
		&models.Favorite{},
		&models.Comment{},
		&models.CommentLike{},
		&models.Follow{},
		&models.Message{},
		&models.Notification{},
		&models.Image{},
		&models.MediaAsset{},
		&models.Shout{},
		&models.Erratum{},
		&models.Question{},
		&models.Collection{},
		&models.AIProviderKey{},
		&models.AIFeedback{},
		&models.AISummarySetting{},
		&models.DocAccessRequest{},
		&models.ViewHistory{},
		&models.DocDailyStat{},
		&models.InviteCode{},
		&models.EmailCode{},
		&models.UserSetting{},
		&models.GlobalNotice{},
		&models.NoticeRead{},
		&models.SiteSetting{},
		&models.StorageSetting{},
		&models.OperationLog{},
		&models.Subscriber{},
	); err != nil {
		return err
	}
	// 常用过滤组合的复合索引。AutoMigrate 只会按字段 tag 建单列索引，
	// 搜索与列表页的 WHERE 是 (kind,status[,published_at]) 与 (author_id,status)
	// 这种组合，单列索引各挑一个仍然要回表扫大量行。
	if err := ensureCompositeIndexes(gdb); err != nil {
		return err
	}
	if err := MigrateFAQ(gdb); err != nil {
		return err
	}
	return ensureSuperAdmin(gdb)
}

// compositeIndex 描述一条复合索引：表名、索引名、列顺序。
// 列顺序按"等值在前、范围/排序在后"排，WHERE kind=? AND status=? ORDER BY published_at
// 才能用上索引的最后一段。
type compositeIndex struct {
	table   string
	name    string
	columns []string
}

var documentIndexes = []compositeIndex{
	// 列表页与搜索的主过滤：kind + status，附带按发布时间的排序段。
	{table: "documents", name: "idx_documents_kind_status_published", columns: []string{"kind", "status", "published_at"}},
	// 个人主页/作者维度的列表：某人的已发布内容。
	{table: "documents", name: "idx_documents_author_status", columns: []string{"author_id", "status"}},
}

// ensureCompositeIndexes 幂等创建复合索引：已有同名索引则跳过。
// 走 Exec 手写 SQL 而不是 Migrator.CreateIndex：CreateIndex 只接受单列名，
// 复合索引要靠字段 tag 定义，而 kind/status/published_at 这些列的 tag 还要
// 继续服务单列索引，不能改。SQLite 与 MySQL 都支持 CREATE [UNIQUE] INDEX 语法，
// 差异只在 IF NOT EXISTS，因此统一先 HasIndex 再建。
func ensureCompositeIndexes(gdb *gorm.DB) error {
	migrator := gdb.Migrator()
	for _, idx := range documentIndexes {
		if migrator.HasIndex(idx.table, idx.name) {
			continue
		}
		sql := fmt.Sprintf("CREATE INDEX %s ON %s (%s)",
			idx.name, idx.table, strings.Join(idx.columns, ", "))
		if err := gdb.Exec(sql).Error; err != nil {
			// 索引建不上不该阻止启动（数据量大时可能锁表超时），但要留痕。
			log.Printf("创建索引 %s 失败（启动继续）: %v", idx.name, err)
		}
	}
	return nil
}

// ensureSuperAdmin 兼容旧数据：如果库里还没有超级管理员，
// 就把最早的 admin（没有 admin 时取最早的用户）提升为超级管理员。
func ensureSuperAdmin(gdb *gorm.DB) error {
	var count int64
	if err := gdb.Model(&models.User{}).Where("role = ?", models.RoleSuperAdmin).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	var u models.User
	err := gdb.Where("role = ?", models.RoleAdmin).Order("id ASC").First(&u).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = gdb.Order("id ASC").First(&u).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil // 空库，等第一位注册用户
		}
		if err != nil {
			return err
		}
	}
	return gdb.Model(&models.User{}).Where("id = ?", u.ID).UpdateColumn("role", models.RoleSuperAdmin).Error
}

// UserCount 返回用户总数，用于启动时的初始化和安全提示。
func UserCount(gdb *gorm.DB) (int64, error) {
	var count int64
	err := gdb.Model(&models.User{}).Count(&count).Error
	return count, err
}

// EnsureBootstrapAdmin 在空库且配置了 FOLIO_ADMIN_USERNAME/PASSWORD 时创建超级管理员。
// 这样可以在对外暴露站点之前先确定管理员，避免第一个访客抢注超管。
func EnsureBootstrapAdmin(gdb *gorm.DB, cfg config.Config) (bool, error) {
	username := strings.TrimSpace(cfg.AdminUsername)
	if username == "" || cfg.AdminPassword == "" {
		return false, nil
	}
	count, err := UserCount(gdb)
	if err != nil {
		return false, err
	}
	if count > 0 {
		return false, nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(cfg.AdminPassword), bcrypt.DefaultCost)
	if err != nil {
		return false, err
	}
	user := models.User{
		Username: username,
		Nickname: username,
		Password: string(hash),
		Role:     models.RoleSuperAdmin,
	}
	if err := gdb.Create(&user).Error; err != nil {
		return false, err
	}
	return true, nil
}

// EnsureSiteSetting 为老库补一条站点设置，之后以数据库里的值为准。
func EnsureSiteSetting(gdb *gorm.DB, cfg config.Config) error {
	var existing models.SiteSetting
	if err := gdb.Select("id", "home_lead_id").Limit(1).Find(&existing).Error; err != nil {
		return err
	}
	if existing.ID != 0 {
		// 老站仅首次升级时接管已置顶的欢迎文。之后只按 ID 定位，改名或手动切回自动均不重置。
		if existing.HomeLeadID != nil {
			return nil
		}
		var ids []uint
		if err := gdb.Model(&models.Document{}).Where("kind = ? AND status = ? AND pinned = ? AND title = ?",
			models.KindArticle, models.StatusPublished, true, "欢迎来到知微").Limit(2).Pluck("id", &ids).Error; err != nil {
			return err
		}
		var lead uint
		if len(ids) == 1 {
			lead = ids[0]
		}
		return gdb.Model(&existing).Where("home_lead_id IS NULL").UpdateColumn("home_lead_id", lead).Error
	}
	setting := models.SiteSetting{
		HomeLeadID:    new(uint),
		SiteName:      cfg.SiteName,
		SiteDesc:      cfg.SiteDesc,
		SiteOwner:     cfg.SiteOwner,
		OwnerGithub:   cfg.SiteGithub,
		AllowRegister: true,
		LoginCaptcha:  cfg.LoginCaptcha,
	}
	return gdb.Create(&setting).Error
}

// PublishScheduled 把到点的定时内容转为已发布。
// 不能用一条 UPDATE 同时 `published_at = publish_at` 和 `publish_at = NULL`：
// GORM 对 map 更新按 key 字母序拼 SQL（publish_at 在 published_at 之前），
// 结果是先清空 publish_at、再把 NULL 读进 published_at——定时内容会丢失发布时间。
// 这里先把到点文档的 publish_at 读出来，再分两步写。
func PublishScheduled(gdb *gorm.DB) error {
	now := time.Now()
	var due []models.Document
	if err := gdb.Select("id", "publish_at").Where("kind IN ?", models.ContentKinds()).
		Where("status = ? AND publish_at IS NOT NULL AND publish_at <= ?", models.StatusScheduled, now).
		Find(&due).Error; err != nil {
		return err
	}
	if len(due) == 0 {
		return nil
	}
	return gdb.Transaction(func(tx *gorm.DB) error {
		for _, doc := range due {
			if doc.PublishAt == nil {
				continue
			}
			if err := tx.Model(&models.Document{}).Where("id = ?", doc.ID).
				Updates(map[string]any{
					"status":       models.StatusPublished,
					"published_at": *doc.PublishAt,
					"publish_at":   nil,
				}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// CleanupSessions 删除已过期或撤销超过七天的登录会话。
func CleanupSessions(gdb *gorm.DB) error {
	now := time.Now()
	return gdb.Where("expires_at < ? OR (revoked_at IS NOT NULL AND revoked_at < ?)", now, now.Add(-7*24*time.Hour)).
		Delete(&models.UserSession{}).Error
}

// CleanupDailyStats 删除已不存在内容的每日统计，避免看板被历史测试数据污染。
func CleanupDailyStats(gdb *gorm.DB) error {
	return gdb.Where("doc_id NOT IN (?)", gdb.Model(&models.Document{}).Select("id")).
		Delete(&models.DocDailyStat{}).Error
}

// openSQLite 打开 SQLite 数据库并设置连接参数。
func openSQLite(path string) (*gorm.DB, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("创建数据目录失败: %w", err)
		}
	}
	dsn := path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
	gdb, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Warn)})
	if err != nil {
		return nil, fmt.Errorf("打开 SQLite 失败: %w", err)
	}
	// 文件型 SQLite 只有单一写者：不限连接池时，写事务与每分钟的维护任务会互相抢锁，
	// 表现为 busy_timeout 排队。与内存模式保持一致，串行化写。
	if sqlDB, err := gdb.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	if err := migrate(gdb); err != nil {
		return nil, fmt.Errorf("数据库迁移失败: %w", err)
	}
	return gdb, nil
}

// openMemory 创建用于测试的内存数据库。
func openMemory() (*gorm.DB, error) {
	dsn := fmt.Sprintf("file:folio-memory-%d?mode=memory&cache=shared&_pragma=busy_timeout(5000)", os.Getpid())
	gdb, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Warn)})
	if err != nil {
		return nil, fmt.Errorf("打开内存数据库失败: %w", err)
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		return nil, err
	}
	// 共享内存库在最后一个连接关闭时会消失，固定单连接保证进程存活期间数据不丢。
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	sqlDB.SetConnMaxLifetime(0)
	if err := migrate(gdb); err != nil {
		return nil, fmt.Errorf("数据库迁移失败: %w", err)
	}
	log.Println("使用内存数据库（重启后数据清空）")
	return gdb, nil
}

// openMySQL 使用配置打开 MySQL 连接。
func openMySQL(cfg config.Config) (*gorm.DB, error) {
	if cfg.MySQLDSN == "" {
		return nil, fmt.Errorf("FOLIO_MYSQL_DSN 不能为空")
	}
	gdb, err := gorm.Open(mysql.Open(cfg.MySQLDSN), &gorm.Config{Logger: logger.Default.LogMode(logger.Warn)})
	if err != nil {
		return nil, fmt.Errorf("连接 MySQL 失败: %w", err)
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(20)
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetConnMaxLifetime(time.Hour)
	if err := migrate(gdb); err != nil {
		return nil, fmt.Errorf("数据库迁移失败: %w", err)
	}
	return gdb, nil
}

// MigrateFAQ 原地迁移旧问答。沿用主键、时间戳、状态和可见性，版本和授权仍指向原文。
func MigrateFAQ(gdb *gorm.DB) error {
	return gdb.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.Notification{}).Where("doc_kind = ?", "faq").UpdateColumn("doc_kind", models.KindDoc).Error; err != nil {
			return err
		}
		return tx.Model(&models.Document{}).Where("kind = ?", "faq").UpdateColumn("kind", models.KindDoc).Error
	})
}
