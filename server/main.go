package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"folio/server/cache"
	"folio/server/config"
	"folio/server/db"
	"folio/server/handlers"
	"folio/server/seed"
	// 把 IANA 时区库嵌进二进制：运行镜像就不必再 apk add tzdata，
	// 部署不依赖弱机对外网的访问（曾因拉 apk 包把服务器构建卡死十几分钟）。
	_ "time/tzdata"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func main() {
	// 时区显式用东八区：镜像不再带 /usr/share/zoneinfo，time.Local 会退回 UTC。
	// 嵌入的 time/tzdata 保证即便容器里没有时区文件也能解析 Asia/Shanghai。
	if loc, err := time.LoadLocation("Asia/Shanghai"); err == nil {
		time.Local = loc
	}
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		log.Fatalf("配置不安全，已拒绝启动: %v", err)
	}
	// 收到 SIGINT/SIGTERM 后进入优雅停机：后台维护任务随之退出，
	// 正在进行的请求（上传、AI 流式回答）有机会收尾。
	rootCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if !cfg.Demo && cfg.SiteURL == "" {
		log.Printf("警告：未设置 FOLIO_SITE_URL，RSS、sitemap 和邮件链接可能受请求 Host 影响")
	}
	if strings.TrimSpace(cfg.TrustedProxies) == "" && !cfg.Demo {
		// 默认信任整段私网：私网内主机可伪造 X-Forwarded-For 绕过按 IP 的限流。
		log.Printf("提示：FOLIO_TRUSTED_PROXIES 未设置，默认信任本机与私网段；公网直连请显式收紧为代理地址")
	}
	if cfg.StorageProvider != "local" && cfg.StorageProvider != "qiniu" {
		log.Fatalf("FOLIO_STORAGE 只能是 local 或 qiniu，当前为 %q", cfg.StorageProvider)
	}
	if cfg.StorageProvider == "qiniu" && !cfg.QiniuEnabled() {
		log.Printf("FOLIO_STORAGE=qiniu 但环境变量凭据不完整；若后台也未保存配置，将回退本地存储")
	}
	gdb, err := db.Open(cfg)
	if err != nil {
		log.Fatalf("数据库初始化失败: %v", err)
	}
	log.Printf("数据库模式: %s", cfg.DBDriver)

	if created, err := db.EnsureBootstrapAdmin(gdb, cfg); err != nil {
		log.Fatalf("创建初始管理员失败: %v", err)
	} else if created {
		log.Printf("已根据 FOLIO_ADMIN_* 创建超级管理员: %s", cfg.AdminUsername)
	}
	if !cfg.Demo {
		if count, err := db.UserCount(gdb); err == nil && count == 0 {
			log.Printf("警告：数据库为空。若站点已对公网开放，第一位注册用户会成为超级管理员；建议设置 FOLIO_ADMIN_USERNAME/FOLIO_ADMIN_PASSWORD，或先在本机完成注册并关闭公开注册。")
		}
	}

	if cfg.Demo {
		if err := seed.Run(gdb, cfg); err != nil {
			log.Printf("演示数据初始化失败: %v", err)
		}
		if err := seed.EnsureDailyStats(gdb); err != nil {
			log.Printf("演示阅读统计初始化失败: %v", err)
		}
	}
	if err := db.EnsureFavoriteFolders(gdb); err != nil {
		log.Printf("收藏夹初始化失败: %v", err)
	}
	if err := db.EnsureSiteSetting(gdb, cfg); err != nil {
		log.Printf("站点设置初始化失败: %v", err)
	}
	if err := db.CleanupDailyStats(gdb); err != nil {
		log.Printf("清理阅读统计失败: %v", err)
	}
	if err := db.PublishScheduled(gdb); err != nil {
		log.Printf("发布定时内容失败: %v", err)
	}
	if err := db.CleanupSessions(gdb); err != nil {
		log.Printf("清理登录会话失败: %v", err)
	}
	// runMaintenance 跑一次维护任务：独立超时 + recover，
	// 单次 panic 或 DB 卡死只影响这一轮，不会带走进程也不会让定时器排队。
	runMaintenance := func(name string, task func(*gorm.DB) error) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("后台维护任务 panic(%s): %v", name, rec)
			}
		}()
		ctx, cancel := context.WithTimeout(rootCtx, 30*time.Second)
		defer cancel()
		if err := task(gdb.WithContext(ctx)); err != nil {
			log.Printf("%s失败: %v", name, err)
		}
	}
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for tick := 1; ; tick++ {
			select {
			case <-rootCtx.Done():
				return
			case <-ticker.C:
			}
			runMaintenance("发布定时内容", db.PublishScheduled)
			// 每小时清理一次过期会话和已不存在内容的统计数据。
			if tick%60 == 0 {
				runMaintenance("清理登录会话", db.CleanupSessions)
				runMaintenance("清理阅读统计", db.CleanupDailyStats)
			}
		}
	}()

	rcache := cache.New(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	defer rcache.Close()

	api := handlers.New(gdb, cfg, rcache)
	api.StartPresenceBroadcast(rootCtx.Done())
	log.Printf("图片存储: %s", api.Storage.Provider())
	// .webmanifest / .ico 的 MIME 依赖扩展名表，必须在 http.Server 起来之前注册。
	handlers.EnsureStaticMIMETypes()
	r := gin.New()
	if err := r.SetTrustedProxies(cfg.TrustedProxyList()); err != nil {
		log.Fatalf("设置可信代理失败: %v", err)
	}
	// /api/ws 的凭据已改走子协议，但仍跳过整个路径，避免旧客户端把 token 带进日志。
	// Gzip 排在 BodyLimit 之前：请求体压缩与响应压缩互不影响，先挂压缩能覆盖
	// BodyLimit 自己写出的 413 文本响应。
	r.Use(
		gin.LoggerWithConfig(gin.LoggerConfig{SkipPaths: []string{"/api/ws"}}),
		gin.Recovery(),
		handlers.SecurityHeaders(cfg),
		handlers.Gzip(),
		handlers.BodyLimit(cfg.MaxUploadMB, cfg.MaxMediaMB()),
		handlers.CORS(cfg),
	)
	api.Routes(r)

	uploadDir, err := filepath.Abs(cfg.UploadDir)
	if err != nil {
		log.Fatalf("上传目录无效: %v", err)
	}
	if err := os.MkdirAll(uploadDir, 0o755); err != nil {
		log.Fatalf("创建上传目录失败: %v", err)
	}
	// /uploads：先找本地文件；本地没有时若该 key 已迁移到对象存储，
	// 由 RedirectUploads 302 过去（切存储后历史文章里的旧地址不 404）。
	r.GET("/uploads/*filepath", func(c *gin.Context) {
		rel := strings.TrimPrefix(c.Param("filepath"), "/")
		full := filepath.Join(uploadDir, filepath.FromSlash(rel))
		if within(uploadDir, full) {
			if info, err := os.Stat(full); err == nil && !info.IsDir() {
				c.File(full)
				return
			}
		}
		api.RedirectUploads(c)
	})
	r.HEAD("/uploads/*filepath", func(c *gin.Context) {
		rel := strings.TrimPrefix(c.Param("filepath"), "/")
		full := filepath.Join(uploadDir, filepath.FromSlash(rel))
		if within(uploadDir, full) {
			if info, err := os.Stat(full); err == nil && !info.IsDir() {
				c.Status(http.StatusOK)
				return
			}
		}
		c.Status(http.StatusNotFound)
	})

	dist, err := filepath.Abs(cfg.WebDist)
	if err != nil {
		// 退化成一个相对路径会让 NoRoute 把进程工作目录当成站点根对外提供文件。
		log.Fatalf("前端目录无效: %v", err)
	}
	serveWeb := false
	if _, err := os.Stat(filepath.Join(dist, "index.html")); err == nil {
		serveWeb = true
	}

	if serveWeb {
		// 构建产物名带 contenthash，交给 StaticAssets 打一年 immutable 头。
		// HEAD 与 GET 同注册，保持 r.Static 原有的语义。
		assets := handlers.StaticAssets(filepath.Join(dist, "assets"))
		r.GET("/assets/*filepath", assets)
		r.HEAD("/assets/*filepath", assets)
		r.NoRoute(func(c *gin.Context) {
			path := c.Request.URL.Path
			if path == "/api" || strings.HasPrefix(path, "/api/") {
				c.JSON(http.StatusNotFound, gin.H{"error": "接口不存在"})
				return
			}
			if strings.HasPrefix(path, "/uploads/") {
				c.String(http.StatusNotFound, "not found")
				return
			}
			rel := strings.TrimPrefix(filepath.Clean(path), "/")
			p := filepath.Join(dist, rel)
			if p == dist || strings.HasPrefix(p, dist+string(filepath.Separator)) {
				if info, err := os.Stat(p); err == nil && !info.IsDir() {
					c.File(p)
					return
				}
			}
			api.ServeIndex(c, dist)
		})
	} else {
		r.NoRoute(func(c *gin.Context) {
			c.JSON(http.StatusNotFound, gin.H{"error": "接口不存在"})
		})
	}

	location := cfg.DBDriver
	if cfg.DBDriver == "sqlite" {
		location += " " + cfg.DBPath
	}
	displayAddr := cfg.Addr
	if strings.HasPrefix(displayAddr, ":") {
		displayAddr = "http://localhost" + displayAddr
	} else {
		displayAddr = "http://" + displayAddr
	}
	log.Printf("知微已启动：%s（数据库：%s）", displayAddr, location)
	// 自建 http.Server：显式连接超时，并支持优雅停机，
	// 避免 Docker/k8s 发 SIGTERM 时把正在进行的上传和 AI 流式回答直接截断。
	//
	// ReadTimeout 取 10 分钟：这是个"读完整个请求体"的上限，媒体上传可达数百 MB，
	// 慢速移动网络下 30 秒会把大文件截断。ReadHeaderTimeout 只覆盖请求头，
	// 用 30 秒足够挡 slowloris。故意不设 WriteTimeout：AI 问答是流式长连接，
	// 固定写超时会把它从中间掐断；写侧靠 IdleTimeout 与反向代理兜底。
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           r,
		ReadHeaderTimeout: 30 * time.Second,
		ReadTimeout:       10 * time.Minute,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP 服务异常退出: %v", err)
		}
	}()
	<-rootCtx.Done()
	stop()
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("优雅停机超时，强制退出: %v", err)
	}
	log.Printf("知微已停止")
}

// within 判断 p 是否位于 root 之内（含等于），用于静态文件路径校验。
func within(root, p string) bool {
	return p == root || strings.HasPrefix(p, root+string(filepath.Separator))
}
