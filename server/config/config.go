package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Addr      string
	Secret    string
	WebDist   string
	Demo      bool
	SiteName  string
	SiteDesc  string
	SiteOwner string
	// SiteGithub 是首页 GitHub 导流按钮与身份链接的初始值；后台「站点设置」可改。
	SiteGithub string
	SiteURL    string

	// 数据库：sqlite（默认）| mysql | memory（进程内 SQLite，重启即清空）
	DBDriver string
	DBPath   string
	MySQLDSN string

	// 上传与对象存储：local（默认）| qiniu
	StorageProvider string
	UploadDir       string
	MaxUploadMB     int
	// 媒体分类上限：视频/音频文件通常远大于图片，默认回落到 MaxUploadMB。
	// 0 表示未单独配置。
	MaxVideoMB int
	MaxAudioMB int

	QiniuAccessKey string
	QiniuSecretKey string
	QiniuBucket    string
	QiniuDomain    string
	QiniuRegion    string
	QiniuPrefix    string

	// AI（可选，官方 Anthropic API；站点 Key 仅用于后台 AI 摘要）
	AIAPIKey  string
	AIModel   string
	AIBaseURL string

	// 问答服务商地址覆盖（可选，留空使用官方地址；代理部署时可改写）
	DeepSeekBaseURL   string
	GLMBaseURL        string
	KimiBaseURL       string
	QwenBaseURL       string
	OpenAIBaseURL     string
	OpenRouterBaseURL string
	OpenCodeBaseURL   string
	OpenCodeGoBaseURL string
	OpenDesignBaseURL string
	OllamaBaseURL     string
	LMStudioBaseURL   string

	// DemoBootSeconds 是 ./scripts/dev-mock.sh 实测的「命令到 health 通过」耗时，
	// 由脚本写入环境变量；仅演示模式透出，正式部署恒为 0。
	DemoBootSeconds int

	// 邮件（可选，用于邮箱验证码、邮箱登录与找回密码）
	SMTPHost     string
	SMTPPort     int
	SMTPUser     string
	SMTPPassword string
	SMTPFrom     string
	SMTPFromName string
	SMTPTLS      bool
	MailDebug    bool

	// 登录图形验证码（可选）
	LoginCaptcha bool
	CaptchaDebug bool

	// QQ 登录（可选）
	QQAppID    string
	QQAppKey   string
	QQRedirect string
	QQAPIBase  string
	WebURL     string

	// Redis 可选：地址为空时自动降级为无缓存模式
	RedisAddr     string
	RedisPassword string
	RedisDB       int

	// 反向代理信任列表；只信任这些来源传来的 X-Forwarded-For。
	TrustedProxies string

	// 首次启动时可直接创建超级管理员，避免“第一个注册者成为超管”的竞态。
	AdminUsername string
	AdminPassword string
}

var adminUsernamePattern = regexp.MustCompile(`^[A-Za-z0-9_]{2,20}$`)

// exampleSecrets 是仓库里出现过的示例密钥，等同于“没有设置”。
// Secret 既签 JWT 又加密落库的 API Key，用示例值等于公开密钥。
var exampleSecrets = map[string]bool{
	"":                                  true,
	"folio-dev-secret-change-me":        true,
	"please-change-this-secret":         true,
	"change-me-to-a-long-random-string": true,
}

func isExampleSecret(secret string) bool {
	return exampleSecrets[strings.TrimSpace(secret)]
}

// randomSecret 生成一次性随机密钥（32 字节的十六进制串），仅用于演示模式。
func randomSecret() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16) + strconv.FormatInt(int64(os.Getpid()), 16)
	}
	return hex.EncodeToString(b)
}

// Validate 拒绝不安全的默认配置，避免带着演示密钥或演示数据上公网。
func (c Config) Validate() error {
	if !c.Demo {
		secret := strings.TrimSpace(c.Secret)
		if isExampleSecret(secret) {
			return errors.New("非演示模式必须设置 FOLIO_SECRET，且不能使用示例默认值")
		}
		if len(secret) < 32 {
			return errors.New("非演示模式的 FOLIO_SECRET 至少需要 32 个字符")
		}
	}
	if c.AdminUsername != "" || c.AdminPassword != "" {
		if !adminUsernamePattern.MatchString(strings.TrimSpace(c.AdminUsername)) {
			return errors.New("FOLIO_ADMIN_USERNAME 需为 2-20 位字母、数字或下划线")
		}
		if len(c.AdminPassword) < 8 || len(c.AdminPassword) > 64 {
			return errors.New("FOLIO_ADMIN_PASSWORD 需为 8-64 位")
		}
	}
	return nil
}

// TrustedProxyList 返回允许携带 X-Forwarded-For 的代理地址。
// 默认信任本机与 Docker 私网（容器部署下 nginx/边缘代理通常就在私网里）；
// 注意：私网内任意主机都能伪造客户端 IP，公网直连时应显式收紧该配置。
func (c Config) TrustedProxyList() []string {
	raw := strings.TrimSpace(c.TrustedProxies)
	if raw == "" {
		raw = "127.0.0.1,::1,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16"
	}
	items := make([]string, 0, 8)
	for _, item := range strings.Split(raw, ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}

func getenv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// demoBootSeconds 只在演示模式读取 FOLIO_DEMO_BOOT_SECONDS，其它模式恒为 0，
// 防止正式站因为误设环境变量把别人的本机耗时当成自己的「启动成绩」。
func demoBootSeconds(demo bool) int {
	if !demo {
		return 0
	}
	value, err := strconv.Atoi(strings.TrimSpace(os.Getenv("FOLIO_DEMO_BOOT_SECONDS")))
	if err != nil || value < 0 {
		return 0
	}
	return value
}

func envBool(key string, fallback bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	if v == "" {
		return fallback
	}
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

// positiveInt 解析正整数环境变量，非法或非正时返回 0（表示未配置）。
func positiveInt(raw string) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

// MaxMediaMB 返回媒体上传（/api/media）的请求体上限：取图片/视频/音频三者最大值，
// 缺省项按 MaxUploadMB 算。BodyLimit 用它放行视频，否则视频会被按图片上限截断。
func (c Config) MaxMediaMB() int {
	mb := c.MaxUploadMB
	if mb < 1 {
		mb = 10
	}
	if c.MaxVideoMB > mb {
		mb = c.MaxVideoMB
	}
	if c.MaxAudioMB > mb {
		mb = c.MaxAudioMB
	}
	return mb
}

func (c Config) AIEnabled() bool {
	return strings.TrimSpace(c.AIAPIKey) != ""
}

func (c Config) QiniuEnabled() bool {
	return strings.TrimSpace(c.QiniuAccessKey) != "" &&
		strings.TrimSpace(c.QiniuSecretKey) != "" &&
		strings.TrimSpace(c.QiniuBucket) != "" &&
		strings.TrimSpace(c.QiniuDomain) != ""
}

func (c Config) QQEnabled() bool {
	return strings.TrimSpace(c.QQAppID) != "" &&
		strings.TrimSpace(c.QQAppKey) != "" &&
		strings.TrimSpace(c.QQRedirect) != ""
}

func Load() Config {
	secret := getenv("FOLIO_SECRET", "folio-dev-secret-change-me")
	driver := strings.ToLower(getenv("FOLIO_DB_DRIVER", "sqlite"))
	dbPath := getenv("FOLIO_DB", "./data/folio.db")

	// 与其它开关统一用 envBool 解析：FOLIO_MEMORY=false 不能再被当成开启。
	if envBool("FOLIO_MEMORY", false) || dbPath == ":memory:" {
		driver = "memory"
	}
	if driver != "mysql" && driver != "memory" {
		driver = "sqlite"
	}

	demo := envBool("FOLIO_DEMO", false)
	if driver == "memory" {
		// 内存模式每次启动都是空库，必须写入演示数据
		demo = true
	}
	// 演示模式不强制要求 FOLIO_SECRET，但示例密钥是公开的，
	// 这里换成一次性随机密钥（重启后旧 token 自然失效）。
	if demo && isExampleSecret(secret) {
		secret = randomSecret()
		log.Println("演示模式使用临时随机密钥，重启后旧会话失效")
	}

	redisDB, _ := strconv.Atoi(getenv("FOLIO_REDIS_DB", "0"))
	uploadMB, _ := strconv.Atoi(getenv("FOLIO_UPLOAD_MAX_MB", "10"))
	if uploadMB < 1 {
		uploadMB = 10
	}
	provider := strings.ToLower(getenv("FOLIO_STORAGE", "local"))
	smtpPort, _ := strconv.Atoi(getenv("FOLIO_SMTP_PORT", "587"))
	if smtpPort <= 0 || smtpPort > 65535 {
		smtpPort = 587
	}
	return Config{
		Addr:      getenv("FOLIO_ADDR", ":8080"),
		Secret:    secret,
		WebDist:   getenv("FOLIO_WEB", "../web/dist"),
		Demo:      demo,
		SiteName:  getenv("FOLIO_SITE_NAME", "知微"),
		SiteDesc:  getenv("FOLIO_SITE_DESC", "在上海做前端，业余写桌面端与本地优先的 AI 工具：数据留在本机，结论要能被验证。这里存放做这些工具的过程与思考。"),
		SiteOwner: getenv("FOLIO_SITE_OWNER", "weijia"),
		SiteGithub: getenv("FOLIO_SITE_GITHUB", ""),
		SiteURL:   strings.TrimRight(getenv("FOLIO_SITE_URL", ""), "/"),

		DBDriver: driver,
		DBPath:   dbPath,
		MySQLDSN: getenv("FOLIO_MYSQL_DSN", ""),

		StorageProvider: provider,
		UploadDir:       getenv("FOLIO_UPLOAD_DIR", "./data/uploads"),
		MaxUploadMB:     uploadMB,
		MaxVideoMB:      positiveInt(getenv("FOLIO_UPLOAD_VIDEO_MB", "")),
		MaxAudioMB:      positiveInt(getenv("FOLIO_UPLOAD_AUDIO_MB", "")),

		QiniuAccessKey: getenv("FOLIO_QINIU_ACCESS_KEY", ""),
		QiniuSecretKey: getenv("FOLIO_QINIU_SECRET_KEY", ""),
		QiniuBucket:    getenv("FOLIO_QINIU_BUCKET", ""),
		QiniuDomain:    strings.TrimRight(getenv("FOLIO_QINIU_DOMAIN", ""), "/"),
		QiniuRegion:    getenv("FOLIO_QINIU_REGION", ""),
		QiniuPrefix:    strings.Trim(getenv("FOLIO_QINIU_PREFIX", "folio"), "/"),

		AIAPIKey:  getenv("FOLIO_AI_API_KEY", getenv("ANTHROPIC_API_KEY", "")),
		AIModel:   getenv("FOLIO_AI_MODEL", "claude-opus-5-5"),
		AIBaseURL: getenv("FOLIO_AI_BASE_URL", ""),

		DeepSeekBaseURL:   getenv("FOLIO_DEEPSEEK_BASE_URL", ""),
		GLMBaseURL:        getenv("FOLIO_GLM_BASE_URL", ""),
		KimiBaseURL:       getenv("FOLIO_KIMI_BASE_URL", ""),
		QwenBaseURL:       getenv("FOLIO_QWEN_BASE_URL", ""),
		OpenAIBaseURL:     getenv("FOLIO_OPENAI_BASE_URL", ""),
		OpenRouterBaseURL: getenv("FOLIO_OPENROUTER_BASE_URL", ""),
		OpenCodeBaseURL:   getenv("FOLIO_OPENCODE_BASE_URL", ""),
		OpenCodeGoBaseURL: getenv("FOLIO_OPENCODE_GO_BASE_URL", ""),
		OpenDesignBaseURL: getenv("FOLIO_OPENDESIGN_BASE_URL", ""),
		OllamaBaseURL:     getenv("FOLIO_OLLAMA_BASE_URL", ""),
		LMStudioBaseURL:   getenv("FOLIO_LMSTUDIO_BASE_URL", ""),

		SMTPHost:     getenv("FOLIO_SMTP_HOST", ""),
		SMTPPort:     smtpPort,
		SMTPUser:     getenv("FOLIO_SMTP_USER", ""),
		SMTPPassword: getenv("FOLIO_SMTP_PASSWORD", ""),
		SMTPFrom:     getenv("FOLIO_SMTP_FROM", ""),
		SMTPFromName: getenv("FOLIO_SMTP_FROM_NAME", ""),
		SMTPTLS:      envBool("FOLIO_SMTP_TLS", smtpPort == 465),
		MailDebug:    envBool("FOLIO_MAIL_DEBUG", false),

		LoginCaptcha: envBool("FOLIO_LOGIN_CAPTCHA", false),
		CaptchaDebug: envBool("FOLIO_CAPTCHA_DEBUG", false),

		QQAppID:    getenv("FOLIO_QQ_APP_ID", ""),
		QQAppKey:   getenv("FOLIO_QQ_APP_KEY", ""),
		QQRedirect: getenv("FOLIO_QQ_REDIRECT", ""),
		QQAPIBase:  getenv("FOLIO_QQ_API_BASE", "https://graph.qq.com"),
		WebURL:     strings.TrimRight(getenv("FOLIO_WEB_URL", ""), "/"),

		RedisAddr:     getenv("FOLIO_REDIS_ADDR", ""),
		RedisPassword: getenv("FOLIO_REDIS_PASSWORD", ""),
		RedisDB:       redisDB,

		DemoBootSeconds: demoBootSeconds(demo),

		TrustedProxies: getenv("FOLIO_TRUSTED_PROXIES", ""),
		AdminUsername:  getenv("FOLIO_ADMIN_USERNAME", ""),
		AdminPassword:  os.Getenv("FOLIO_ADMIN_PASSWORD"),
	}
}
