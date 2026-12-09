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
	); err != nil {
		return err
	}
	// 常用过滤组合的复合索引。AutoMigrate 只会按字段 tag 建单列索引，
	// 搜索与列表页的 WHERE 是 (kind,status[,published_at]) 与 (author_id,status)
	// 这种组合，单列索引各挑一个仍然要回表扫大量行。
	if err := ensureCompositeIndexes(gdb); err != nil {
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
// 关于页的草稿问答只在设置行第一次落库时写一次：用户改过（或刻意清空）
// 之后再次启动不得回填，否则删掉的问答会自己长回来。
func EnsureSiteSetting(gdb *gorm.DB, cfg config.Config) error {
	var count int64
	if err := gdb.Model(&models.SiteSetting{}).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return ensureAboutDraft(gdb)
	}
	setting := models.SiteSetting{
		SiteName:      cfg.SiteName,
		SiteDesc:      cfg.SiteDesc,
		SiteOwner:     cfg.SiteOwner,
		OwnerGithub:   cfg.SiteGithub,
		AllowRegister: true,
		LoginCaptcha:  cfg.LoginCaptcha,
		AboutSeeded:   true,
	}
	setting.OwnerIntro, setting.OwnerStatus, setting.AboutQA = aboutDraft()
	// 首页首屏的身份行只读 owner.bio；首次建库不写这一句，新站首页就会缺掉
	// 「这是谁的花园」，关于页有自述也带不过来。这里给一句可改的默认自述。
	setting.OwnerBio = ownerBioDraft()
	return gdb.Create(&setting).Error
}

// ensureAboutDraft 给"老库升级上来、还从未写过草稿"的设置行补一次草稿。
// 判定只看 AboutSeeded 这个一次性标记，不看内容是否为空：作者可能主动清空问答、
// 介绍和状态行，那是明确的删除意图，按"全空就补"会让删掉的内容在重启后长回来。
// 补写时也只更新仍然为空的字段，不用整行 Save 盖掉状态行、里程碑与「此刻在做」。
func ensureAboutDraft(gdb *gorm.DB) error {
	var setting models.SiteSetting
	if err := gdb.First(&setting, 1).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	// owner_bio 不属于「关于我草稿」那套一次性标记：它是首页身份行的成立条件，
	// 老库哪怕已经补过关于草稿，也可能从没写过 bio。这里单独在空值时补一次，
	// 作者填过就永不覆盖。
	bioColumns := []string{}
	bioPatch := models.SiteSetting{}
	if strings.TrimSpace(setting.OwnerBio) == "" {
		bioPatch.OwnerBio = ownerBioDraft()
		bioColumns = append(bioColumns, "owner_bio")
	}
	if setting.AboutSeeded {
		if len(bioColumns) == 0 {
			return nil
		}
		return gdb.Model(&models.SiteSetting{}).Where("id = ?", setting.ID).
			Select(bioColumns).Updates(&bioPatch).Error
	}
	intro, status, qa := aboutDraft()
	patch := models.SiteSetting{AboutSeeded: true}
	columns := []string{"about_seeded"}
	if strings.TrimSpace(setting.OwnerIntro) == "" {
		patch.OwnerIntro = intro
		columns = append(columns, "owner_intro")
	}
	if strings.TrimSpace(setting.OwnerStatus) == "" {
		patch.OwnerStatus = status
		columns = append(columns, "owner_status")
	}
	if len(setting.AboutQA) == 0 {
		patch.AboutQA = qa
		columns = append(columns, "about_qa")
	}
	if len(bioColumns) > 0 {
		patch.OwnerBio = bioPatch.OwnerBio
		columns = append(columns, "owner_bio")
	}
	// Select + 结构体 Updates（而不是 map）：切片列要走 serializer:json，
	// map 里的 Go 切片会被原样塞进 SQL；只勾选这几列，其余字段一概不动。
	return gdb.Model(&models.SiteSetting{}).Where("id = ?", setting.ID).
		Select(columns).Updates(&patch).Error
}

// aboutDraft 是「关于我」的初始草稿：问答六条 + 三段介绍 + 一句状态。
// 里程碑与本刻在做故意留空——那两处必须由作者自己填真实内容，编不出来。
// ownerBioDraft 是首页身份行的一句话自述：作者可在后台「关于我」里改写。
func ownerBioDraft() string {
	return "前端工程师，业余写本地优先的工具"
}

func aboutDraft() (string, string, []models.AboutQAItem) {
	intro := strings.Join([]string{
		"我做这个站，是因为想有一个完全由自己决定的角落：写下来的东西不会因为平台调整而消失，页面长什么样、打开有多快也由我自己负责。",
		"从数据库到首屏渲染都是一个人在做。这件事的好处是每个决定都能一以贯之，代价是必须把复杂度压到自己能长期维护的程度，所以这里没有花哨的架构，只有能跑很多年的简单实现。",
		"如果这个站里的某篇文章、某个工具对你有用，或者你正在做类似的事想聊聊，随时可以联系我。",
	}, "\n\n")
	status := "一个人维护这个站：文章、知识库和工具放在一起。"
	qa := []models.AboutQAItem{
		{
			Question: "为什么是 Go，而不是 Node？",
			Answer:   "一个人维护整站时，我优先选部署简单、并发模型清楚、能单二进制交付的技术。这个站从鉴权、内容、搜索到实时消息都在同一个 Go 进程里。",
		},
		{
			Question: "为什么自托管，而不是用现成博客平台？",
			Answer:   "我想完整拥有数据、渲染链路和性能预算，也想验证「一个人能不能把产品做到上线标准」。",
		},
		{
			Question: "这个站最难的三个地方？",
			Answer:   "私密文档的逐级授权、编辑体验的自动保存与竞态处理、以及首屏性能（直出、缓存与 CLS 一起治）。每一处都能在文章或项目里找到记录。",
		},
		{
			Question: "你在找什么样的机会？",
			Answer:   "让我独立负责一块完整产品，或能把工程标准带进团队的角色。可以直接邮件联系。",
		},
		{
			Question: "平时怎么工作？",
			Answer:   "小步提交、先写测试、把决定写下来。这个站的提交历史和变更记录本身就是工作方式。",
		},
		{
			Question: "除了写代码还在做什么？",
			Answer:   "写作、整理知识库、折腾自部署。文档树和知识库就是这些年的积累。",
		},
	}
	return intro, status, qa
}

// PublishScheduled 把到点的定时内容转为已发布。
// 不能用一条 UPDATE 同时 `published_at = publish_at` 和 `publish_at = NULL`：
// GORM 对 map 更新按 key 字母序拼 SQL（publish_at 在 published_at 之前），
// 结果是先清空 publish_at、再把 NULL 读进 published_at——定时内容会丢失发布时间。
// 这里先把到点文档的 publish_at 读出来，再分两步写。
func PublishScheduled(gdb *gorm.DB) error {
	now := time.Now()
	var due []models.Document
	if err := gdb.Select("id", "publish_at").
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
