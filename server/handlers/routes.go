package handlers

import (
	"net/http"
	"strings"
	"time"

	"folio/server/art"
	"folio/server/config"

	"github.com/gin-gonic/gin"
)

func CORS(cfg config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		if origin := strings.TrimSpace(c.GetHeader("Origin")); origin != "" {
			// 用追加而不是覆盖：Gzip 中间件也会往 Vary 里写 Accept-Encoding，
			// 覆盖掉它会让缓存把压缩过的响应发给不支持 gzip 的客户端。
			appendVary(c.Writer.Header(), "Origin")
			if originAllowed(cfg, origin) {
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Access-Control-Allow-Credentials", "true")
				c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type")
				c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
				c.Header("Access-Control-Max-Age", "600")
			}
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func (a *API) Routes(r *gin.Engine) {
	r.GET("/feed.xml", a.RSSFeed)
	r.HEAD("/feed.xml", a.RSSFeed)
	r.GET("/sitemap.xml", a.Sitemap)
	r.HEAD("/sitemap.xml", a.Sitemap)
	r.GET("/robots.txt", a.Robots)
	r.HEAD("/robots.txt", a.Robots)

	g := r.Group("/api")

	g.GET("/health", a.Health)
	// 会话探活：未登录返回 200 + user:null，而不是 401。
	// 公开站每个访客首屏都会探活，401 会让控制台与监控里充满"错误"，
	// 真正的未授权访问反而被噪音淹没。
	g.GET("/session", a.OptionalAuth(), a.Session)
	g.GET("/ws", a.WebSocket)

	// 生成式视觉资源
	g.GET("/art/cover.svg", a.CoverArt)
	g.GET("/art/cover.png", a.CoverPNG)
	g.HEAD("/art/cover.png", a.CoverPNG)
	g.GET("/art/avatar.svg", a.AvatarArt)

	// 站点与发现
	g.GET("/site", a.SiteHome)
	g.GET("/site/features", a.SiteFeatures)
	g.GET("/timeline", a.Timeline)
	g.GET("/projects", a.ProjectList)
	// 外链作品：卡片指向站外（图解长文 / 精读报告），公开只读。
	g.GET("/works", a.WorkList)
	// 全站聚合搜索：按资源类型分组，覆盖文章/媒体/项目/合集/策展/外链作品。
	g.GET("/search/all", a.GlobalSearch)
	g.GET("/tags", a.Tags)
	g.GET("/categories", a.CategoryList)
	g.GET("/doc-tree", a.OptionalAuth(), a.DocTree)
	g.GET("/users", a.UserSearch)
	g.GET("/users/:username", a.OptionalAuth(), a.UserProfile)
	g.GET("/users/:username/followers", a.OptionalAuth(), a.Followers)
	g.GET("/users/:username/favorite-folders", a.OptionalAuth(), a.PublicFavoriteFolders)
	g.GET("/users/:username/favorites", a.OptionalAuth(), a.PublicFavorites)
	g.GET("/users/:username/following", a.OptionalAuth(), a.Following)

	// 内容（统一文档表）。只有超级管理员和管理员可以创作。
	g.GET("/search", a.OptionalAuth(), a.Search)
	g.GET("/series", a.SeriesList)
	g.GET("/series/:id", a.SeriesDetail)
	// 资源型内容：faq/reading/report 走同一 documents 表与 StaffOnly 编辑，
	// 只在自己的列表页公开，绝不进文章/知识库/搜索/RSS。
	g.GET("/faq", a.FaqList)
	g.GET("/reading", a.ReadingList)
	g.GET("/reports", a.ReportList)
	g.GET("/doc-links", a.OptionalAuth(), a.DocLinks)
	g.GET("/graph", a.OptionalAuth(), a.Graph)
	g.GET("/docs", a.OptionalAuth(), a.DocList)
	g.GET("/docs/:id", a.OptionalAuth(), a.DocDetail)
	g.GET("/docs/:id/access", a.OptionalAuth(), a.docAccessInfo)
	g.GET("/docs/:id/backlinks", a.OptionalAuth(), a.DocBacklinks)
	g.GET("/docs/:id/timeline", a.OptionalAuth(), a.DocTimeline)
	g.GET("/docs/:id/related", a.OptionalAuth(), a.RelatedDocs)
	g.GET("/docs/:id/neighbors", a.OptionalAuth(), a.DocNeighbors)
	authedDocs := g.Group("")
	authedDocs.Use(a.Auth())
	authedDocs.GET("/docs/:id/revisions", a.RevisionList)
	authedDocs.GET("/docs/:id/revisions/:revisionID", a.RevisionDetail)
	authedDocs.POST("/docs/:id/revisions/:revisionID/restore", a.RevisionRestore)
	g.GET("/docs/:id/edit", a.Auth(), a.StaffOnly(), a.DocEdit)
	g.GET("/docs/:id/comments", a.OptionalAuth(), a.CommentList)
	g.POST("/docs", a.Auth(), a.StaffOnly(), a.DocCreate)
	g.PUT("/docs/:id", a.Auth(), a.StaffOnly(), a.DocUpdate)
	g.DELETE("/docs/:id", a.Auth(), a.StaffOnly(), a.DocDelete)
	g.POST("/docs/:id/like", a.Auth(), a.DocLike)
	g.POST("/docs/:id/favorite", a.Auth(), a.DocFavorite)
	g.POST("/docs/:id/comments", a.Auth(), a.CommentCreate)

	// 图片：只有可以写作的角色能上传，图片本身通过 /uploads 静态访问
	g.POST("/images", a.Auth(), a.ImageUpload)
	g.GET("/images", a.Auth(), a.StaffOnly(), a.ImageList)
	g.DELETE("/images/:id", a.Auth(), a.StaffOnly(), a.ImageDelete)
	g.POST("/attachments", a.Auth(), a.StaffOnly(), a.AttachmentUpload)

	// 媒体资源：13 类媒体与资源下载共用 media_assets 表。公开读、写操作 StaffOnly。
	// 列表挂 OptionalAuth：匿名只看已发布，管理员可带 status=all 看隐藏项。
	g.GET("/media", a.OptionalAuth(), a.MediaList)
	g.GET("/media/:id", a.MediaDetail)
	g.POST("/media/:id/download", a.MediaDownload)
	g.POST("/media", a.Auth(), a.StaffOnly(), a.MediaUpload)
	g.PUT("/media/:id", a.Auth(), a.StaffOnly(), a.MediaUpdate)
	g.DELETE("/media/:id", a.Auth(), a.StaffOnly(), a.MediaDelete)

	// UGC：留言墙/勘误/提问箱。新提交默认 pending，审核后才公开；写操作需登录。
	g.GET("/shouts", a.ShoutList)
	g.GET("/errata", a.ErratumList)
	g.GET("/questions", a.QuestionList)
	g.GET("/collections", a.CollectionList)
	g.GET("/collections/:id", a.OptionalAuth(), a.CollectionDetail)

	g.DELETE("/comments/:id", a.Auth(), a.CommentDelete)
	g.POST("/comments/:id/like", a.Auth(), a.CommentLike)

	// 文章分类
	g.POST("/categories", a.Auth(), a.StaffOnly(), a.CategoryCreate)
	g.PUT("/categories/:id", a.Auth(), a.StaffOnly(), a.CategoryUpdate)
	g.DELETE("/categories/:id", a.Auth(), a.StaffOnly(), a.CategoryDelete)

	// 认证
	g.GET("/auth/captcha", a.CaptchaImage)
	g.GET("/auth/qq/status", a.QQStatus)
	g.GET("/auth/qq/url", a.QQURL)
	g.GET("/auth/qq/callback", a.QQCallback)
	g.POST("/auth/qq/exchange", a.QQExchange)
	g.GET("/auth/email/status", a.EmailStatus)
	g.POST("/auth/email/code", a.OptionalAuth(), a.SendEmailCode)
	g.POST("/auth/email/login", a.EmailLogin)
	g.POST("/auth/password/reset", a.ResetPassword)
	g.POST("/auth/register", a.Register)
	g.POST("/auth/login", a.Login)

	authed := g.Group("")
	authed.Use(a.Auth())
	authed.POST("/auth/logout", a.Logout)
	authed.GET("/me", a.Me)
	authed.PUT("/me", a.MeUpdate)
	authed.PUT("/me/email", a.BindEmail)
	authed.PUT("/me/password", a.MePassword)
	authed.GET("/me/settings", a.MeSettings)
	authed.PUT("/me/featured-doc", a.StaffOnly(), a.SetFeaturedDoc)
	authed.GET("/me/login-records", a.MyLoginRecords)
	authed.PUT("/me/settings", a.MeSettingsUpdate)
	authed.GET("/me/docs", a.MyDocs)
	authed.GET("/me/favorites", a.MyFavorites)
	authed.GET("/me/history", a.MyHistory)
	authed.GET("/me/access-requests", a.myAccessRequests)
	authed.GET("/me/access-requests/outgoing", a.myOutgoingAccessRequests)
	authed.GET("/me/series", a.StaffOnly(), a.MySeries)
	authed.POST("/series", a.StaffOnly(), a.SeriesCreate)
	authed.PUT("/series/:id", a.StaffOnly(), a.SeriesUpdate)
	authed.DELETE("/series/:id", a.StaffOnly(), a.SeriesDelete)
	authed.DELETE("/access-requests/:id", a.cancelAccessRequest)
	authed.POST("/docs/:id/access-requests", a.docAccessRequest)
	authed.PUT("/access-requests/:id", a.handleAccessRequest)
	authed.DELETE("/me/history", a.ClearHistory)
	authed.GET("/favorite-folders", a.FavoriteFolderList)
	authed.POST("/favorite-folders", a.FavoriteFolderCreate)
	authed.PUT("/favorite-folders/:id", a.FavoriteFolderUpdate)
	authed.DELETE("/favorite-folders/:id", a.FavoriteFolderDelete)
	authed.GET("/ai/status", a.StaffOnly(), a.AIStatus)
	authed.POST("/ai/analyze", a.StaffOnly(), a.AIAnalyze)
	authed.GET("/ai/providers", a.AIProviders)
	authed.GET("/ai/models", a.AIListModels)
	authed.GET("/ai/meta", a.AIMeta)
	authed.GET("/ai/keys", a.AIKeys)
	authed.PUT("/ai/keys", a.AISaveKey)
	authed.DELETE("/ai/keys/:provider", a.AIDeleteKey)
	authed.POST("/ai/ask", a.AIAsk)
	authed.POST("/ai/navigate", a.AINavigate)
	authed.POST("/ai/explain-code", a.AIExplainCode)
	authed.POST("/ai/ask/stream", a.AIAskStream)
	authed.POST("/ai/translate", a.AITranslate)
	authed.POST("/ai/feedback", a.AIFeedback)
	authed.GET("/inbox", a.Inbox)
	authed.GET("/me/sessions", a.MySessions)
	// 长期 API 令牌：给脚本/外部工具（illustrated-book 等）用 Bearer 调用。
	authed.GET("/me/api-tokens", a.APITokenList)
	authed.POST("/me/api-tokens", a.APITokenCreate)
	authed.DELETE("/me/api-tokens/:id", a.APITokenRevoke)
	authed.DELETE("/me/sessions/:id", a.SessionRevoke)
	authed.POST("/me/sessions/revoke-others", a.SessionsRevokeOthers)
	authed.POST("/me/sessions/revoke-all", a.SessionsRevokeAll)

	authed.POST("/users/:username/follow", a.FollowUser)
	authed.DELETE("/users/:username/follow", a.UnfollowUser)

	// UGC 写：留言/勘误/提问，新提交一律 pending。
	authed.POST("/shouts", a.ShoutCreate)
	authed.POST("/errata", a.ErratumCreate)
	authed.POST("/questions", a.QuestionCreate)

	// 策展：官方（StaffOnly）+ 读者自建，共用 collections 表。
	authed.POST("/collections", a.CollectionCreate)
	authed.PUT("/collections/:id", a.CollectionUpdate)
	authed.DELETE("/collections/:id", a.CollectionDelete)

	authed.GET("/notifications", a.Notifications)
	authed.POST("/notifications/read", a.NotificationsRead)
	authed.POST("/notifications/:id/read", a.NotificationRead)
	authed.GET("/notices", a.Notices)
	authed.POST("/notices/read", a.NoticesRead)

	authed.GET("/messages/conversations", a.Conversations)
	authed.GET("/messages/with/:username", a.MessageThread)
	authed.POST("/messages/with/:username", a.MessageSend)

	admin := g.Group("/admin")
	admin.Use(a.Auth())
	admin.GET("/stats", a.StaffOnly(), a.AdminStats)
	admin.GET("/dashboard", a.StaffOnly(), a.AdminDashboard)
	admin.GET("/export", a.StaffOnly(), a.ExportContent)
	admin.GET("/ai-feedback", a.StaffOnly(), a.AdminAIFeedback)
	admin.POST("/publish/review", a.StaffOnly(), a.PublishReview)
	admin.POST("/markdown/format", a.StaffOnly(), a.MarkdownFormat)
	admin.GET("/settings", a.SuperAdminOnly(), a.AdminSettings)
	admin.PUT("/settings", a.SuperAdminOnly(), a.AdminSettingsUpdate)
	admin.GET("/access", a.SuperAdminOnly(), a.AdminAccess)
	admin.PUT("/access", a.SuperAdminOnly(), a.AdminAccessUpdate)
	admin.GET("/storage", a.SuperAdminOnly(), a.AdminStorage)
	// 本地→对象存储的一次性迁移：启动 / 查进度。仅超管。
	admin.POST("/storage/migrate", a.SuperAdminOnly(), a.AdminStorageMigrate)
	admin.GET("/storage/migrate/status", a.SuperAdminOnly(), a.AdminStorageMigrateStatus)
	admin.PUT("/storage", a.SuperAdminOnly(), a.AdminStorageUpdate)
	admin.POST("/storage/test", a.SuperAdminOnly(), a.AdminStorageTest)
	admin.GET("/ai-summary", a.SuperAdminOnly(), a.AdminAISummary)
	admin.PUT("/ai-summary", a.SuperAdminOnly(), a.AdminAISummaryUpdate)
	admin.DELETE("/ai-summary", a.SuperAdminOnly(), a.AdminAISummaryDelete)
	admin.GET("/logs", a.SuperAdminOnly(), a.AdminLogs)
	admin.GET("/notices", a.StaffOnly(), a.AdminNotices)
	admin.POST("/notices", a.StaffOnly(), a.AdminNoticeCreate)
	admin.DELETE("/notices/:id", a.StaffOnly(), a.AdminNoticeDelete)
	admin.GET("/docs", a.StaffOnly(), a.AdminDocs)
	// UGC 审核队列
	admin.GET("/moderation/shouts", a.StaffOnly(), a.ModerationShoutList)
	admin.POST("/moderation/shouts/:id/:action", a.StaffOnly(), a.ModerationShout)
	admin.GET("/moderation/errata", a.StaffOnly(), a.ModerationErratumList)
	admin.POST("/moderation/errata/:id/:action", a.StaffOnly(), a.ModerationErratum)
	admin.GET("/moderation/questions", a.StaffOnly(), a.ModerationQuestionList)
	admin.POST("/moderation/questions/:id/answer", a.StaffOnly(), a.ModerationQuestion)
	admin.POST("/moderation/questions/:id/reject", a.StaffOnly(), a.ModerationRejectQuestion)
	admin.GET("/moderation/collections", a.StaffOnly(), a.ModerationCollectionList)
	admin.POST("/moderation/collections/:id/:action", a.StaffOnly(), a.ModerationCollection)
	admin.GET("/projects", a.StaffOnly(), a.AdminProjectList)
	admin.POST("/projects", a.StaffOnly(), a.ProjectCreate)
	admin.PUT("/projects/:id", a.StaffOnly(), a.ProjectUpdate)
	admin.DELETE("/projects/:id", a.StaffOnly(), a.ProjectDelete)
	// 外链作品管理：后台增删改 + 给 illustrated-book 的幂等推送入口。
	admin.GET("/works", a.StaffOnly(), a.AdminWorkList)
	admin.POST("/works", a.StaffOnly(), a.WorkCreate)
	admin.PUT("/works/:id", a.StaffOnly(), a.WorkUpdate)
	admin.DELETE("/works/:id", a.StaffOnly(), a.WorkDelete)
	// 推送入口用独立前缀，避免与 /works/:id 的动态段在某些路由实现里冲突。
	admin.POST("/works-publish", a.StaffOnly(), a.WorkPublish)
	admin.GET("/users", a.SuperAdminOnly(), a.AdminUsers)
	admin.POST("/users", a.SuperAdminOnly(), a.AdminCreateUser)
	admin.GET("/invites", a.SuperAdminOnly(), a.AdminInvites)
	admin.POST("/invites", a.SuperAdminOnly(), a.AdminInviteCreate)
	admin.DELETE("/invites/:id", a.SuperAdminOnly(), a.AdminInviteDelete)
	admin.DELETE("/users/:id", a.SuperAdminOnly(), a.AdminDeleteUser)
	admin.PUT("/users/:id/role", a.SuperAdminOnly(), a.AdminUpdateRole)
}

// healthMode 把 DB 驱动归一成对外可说的运行模式：demo 优先，其余按驱动名。
// 只输出这三档，绝不暴露 DB 路径、SMTP 或 Redis 地址。
func healthMode(cfg config.Config) string {
	if cfg.Demo {
		return "demo"
	}
	switch cfg.DBDriver {
	case "sqlite", "memory":
		return "sqlite"
	case "mysql":
		return "mysql"
	default:
		return cfg.DBDriver
	}
}

func (a *API) Health(c *gin.Context) {
	dbStatus := "up"
	if sqlDB, err := a.DB.DB(); err != nil {
		dbStatus = "down"
	} else if err := sqlDB.PingContext(c.Request.Context()); err != nil {
		dbStatus = "down"
	}
	redisStatus := "off"
	if a.Cache.Enabled() {
		if err := a.Cache.Ping(c.Request.Context()); err != nil {
			redisStatus = "down"
		} else {
			redisStatus = "up"
		}
	}
	storageProvider := "local"
	if a.Storage != nil {
		storageProvider = a.Storage.Provider()
	}
	uptime := int64(0)
	if !a.startedAt.IsZero() {
		uptime = int64(time.Since(a.startedAt).Seconds())
		if uptime < 0 {
			uptime = 0
		}
	}
	status := http.StatusOK
	if dbStatus != "up" {
		status = http.StatusServiceUnavailable
	}
	c.JSON(status, gin.H{
		"ok":            dbStatus == "up",
		"db":            a.Cfg.DBDriver,
		"dbStatus":      dbStatus,
		"redis":         redisStatus,
		"storage":       storageProvider,
		"uptimeSeconds": uptime,
		"mode":          healthMode(a.Cfg),
		"time":          time.Now(),
	})
}

func (a *API) CoverArt(c *gin.Context) {
	seed := c.Query("seed")
	title := c.Query("title")
	kind := c.Query("kind")
	if seed == "" {
		seed = title
	}
	if runeLen(seed) > 120 {
		seed = string([]rune(seed)[:120])
	}
	if runeLen(title) > 80 {
		title = string([]rune(title)[:80])
	}
	c.Header("Content-Type", "image/svg+xml; charset=utf-8")
	c.Header("Cache-Control", "public, max-age=86400")
	c.String(http.StatusOK, art.CoverSVG(seed, title, kind))
}

func (a *API) AvatarArt(c *gin.Context) {
	c.Header("Content-Type", "image/svg+xml; charset=utf-8")
	c.Header("Cache-Control", "public, max-age=604800")
	c.String(http.StatusOK, art.AvatarSVG(c.Query("seed")))
}
