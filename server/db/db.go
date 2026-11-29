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
		&models.Like{},
		&models.FavoriteFolder{},
		&models.Favorite{},
		&models.Comment{},
		&models.CommentLike{},
		&models.Follow{},
		&models.Message{},
		&models.Notification{},
		&models.Image{},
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
	); err != nil {
		return err
	}
	return ensureSuperAdmin(gdb)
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
	var count int64
	if err := gdb.Model(&models.SiteSetting{}).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	return gdb.Create(&models.SiteSetting{
		SiteName:      cfg.SiteName,
		SiteDesc:      cfg.SiteDesc,
		SiteOwner:     cfg.SiteOwner,
		AllowRegister: true,
		LoginCaptcha:  cfg.LoginCaptcha,
	}).Error
}

// PublishScheduled 把到点的定时内容转为已发布。
func PublishScheduled(gdb *gorm.DB) error {
	return gdb.Model(&models.Document{}).
		Where("status = ? AND publish_at IS NOT NULL AND publish_at <= ?", models.StatusScheduled, time.Now()).
		Updates(map[string]any{
			"status":       models.StatusPublished,
			"published_at": gorm.Expr("publish_at"),
			"publish_at":   nil,
		}).Error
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

// EnsureFavoriteFolders 为所有用户补齐默认收藏夹，并把旧收藏归入默认收藏夹。
func EnsureFavoriteFolders(gdb *gorm.DB) error {
	var users []models.User
	if err := gdb.Select("id").Find(&users).Error; err != nil {
		return err
	}
	for _, user := range users {
		var folder models.FavoriteFolder
		err := gdb.Where("user_id = ? AND is_default = ?", user.ID, true).First(&folder).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			// 只有“确实没有默认收藏夹”才创建，瞬时错误不该造出第二个默认夹。
			return err
		}
		if err != nil {
			folder = models.FavoriteFolder{UserID: user.ID, Name: "默认收藏夹", IsDefault: true}
			if createErr := gdb.Create(&folder).Error; createErr != nil {
				if findErr := gdb.Where("user_id = ? AND name = ?", user.ID, "默认收藏夹").First(&folder).Error; findErr != nil {
					return createErr
				}
				gdb.Model(&folder).UpdateColumn("is_default", true)
			}
		}
		if err := gdb.Model(&models.Favorite{}).
			Where("user_id = ? AND (folder_id IS NULL OR folder_id = 0)", user.ID).
			UpdateColumn("folder_id", folder.ID).Error; err != nil {
			return err
		}
	}
	return nil
}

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
