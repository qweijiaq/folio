package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"folio/server/cache"
	"folio/server/config"
	foliomail "folio/server/mail"
	"folio/server/models"
	"folio/server/storage"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/mojocn/base64Captcha"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type API struct {
	DB      *gorm.DB
	Cfg     config.Config
	Cache   *cache.Cache
	Mail    foliomail.Mailer
	Captcha base64Captcha.Store
	Hub     *wsHub
	Storage *storage.Manager
	Limiter *rateLimiter
	// home 是匿名首页数据的短 TTL 缓存（见 site.go 的 homeCache）。
	home      homeCache
	frontpage homeCache
	// visibility 是按查看者缓存的文档可见性索引（见 doc_visibility.go）。
	visibility visibilityCache
	// settings 是站点设置的短 TTL 缓存（见 settings.go 的 siteSettingCache）。
	settings siteSettingCache
	// startedAt 记录进程启动时刻，/api/health 的 uptimeSeconds 由它推算。
	startedAt time.Time
	// 本地→对象存储迁移的状态与映射（见 storage_migrate.go）。同一时刻只允许一个迁移。
	migrateMu    sync.Mutex
	migrateState *migrationJob
	// migratedKeys 记录 原 key → 七牛 URL：正文改写与旧 /uploads 链接兜底重定向都用它。
	migratedKeys map[string]string
	// migrateTarget 是迁移时的目标存储；生产为空表示用 Storage.For("qiniu")，测试可替换。
	migrateTarget storage.Storage
}

// New 创建 API 实例，初始化缓存、邮件、会话与存储依赖。
func New(db *gorm.DB, cfg config.Config, rc *cache.Cache) *API {
	if rc == nil {
		rc = &cache.Cache{}
	}
	api := &API{
		DB:        db,
		Cfg:       cfg,
		Cache:     rc,
		Mail:      foliomail.New(cfg),
		Captcha:   base64Captcha.NewMemoryStore(20240, 5*time.Minute),
		Hub:       newWSHub(),
		Storage:   storage.New(cfg),
		Limiter:   newRateLimiter(),
		startedAt: time.Now(),
	}
	api.loadStorageSetting()
	return api
}

// fail 以指定状态码返回错误并中止后续处理器。
func fail(c *gin.Context, status int, msg string) {
	c.AbortWithStatusJSON(status, gin.H{"error": msg})
}

// bad 返回 400 错误响应。
func bad(c *gin.Context, msg string) { fail(c, http.StatusBadRequest, msg) }

// pageParams 解析分页参数并将页码与页大小限制在安全范围内。
func pageParams(c *gin.Context) (page, size int) {
	page, _ = strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ = strconv.Atoi(c.DefaultQuery("pageSize", "12"))
	if page < 1 {
		page = 1
	}
	if page > 10000 {
		page = 10000
	}
	if size < 1 || size > 50 {
		size = 12
	}
	return
}

type tokenClaims struct {
	UserID uint   `json:"uid"`
	Role   string `json:"role"`
	Epoch  int    `json:"epoch"`
	Type   string `json:"typ"`
	jwt.RegisteredClaims
}

// randomTokenID 生成 128 位随机标识，同时用作 JWT jti 与会话标识。
// 生成失败必须返回错误：退化成时间戳会让这些标识可被猜测。
func randomTokenID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// authTokenCookie 是承载会话令牌的 httpOnly Cookie 名。
// 页面脚本读不到它，XSS 就无法把令牌偷走；写请求另有来源校验（见 csrfBlocked）。
const authTokenCookie = "folio_token"

// authCookieMaxAge 与 issueToken 签发的会话有效期保持一致（30 天）。
const authCookieMaxAge = 30 * 24 * 60 * 60

// requestIsHTTPS 判断当前请求是否走 HTTPS，条件与 security.go 的 HSTS 头一致。
func requestIsHTTPS(c *gin.Context) bool {
	return c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
}

// setAuthCookie 在签发令牌后把它写入浏览器会话 Cookie。
func (a *API) setAuthCookie(c *gin.Context, token string) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     authTokenCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   authCookieMaxAge,
		Secure:   requestIsHTTPS(c),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// clearAuthCookie 登出时删除会话 Cookie；属性需与写入时一致才能可靠清除。
func (a *API) clearAuthCookie(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     authTokenCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Secure:   requestIsHTTPS(c),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// issueToken 为用户签发会话令牌并写入 httpOnly Cookie。
func (a *API) issueToken(c *gin.Context, u *models.User) (string, error) {
	return a.issueSessionToken(c, u, 30*24*time.Hour, "", "")
}

// issueSessionToken 是会话/令牌签发的统一实现：网页登录与长期 API 令牌都走这里，
// 区别只在有效期、Kind 与 Label。返回的明文 token 只应交给调用方返回一次。
func (a *API) issueSessionToken(c *gin.Context, u *models.User, ttl time.Duration, kind, label string) (string, error) {
	now := time.Now()
	expiresAt := now.Add(ttl)
	tokenID, err := randomTokenID()
	if err != nil {
		return "", err
	}
	claims := tokenClaims{
		UserID: u.ID,
		Role:   u.Role,
		Epoch:  u.AuthEpoch,
		Type:   "access",
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        tokenID,
			Subject:   u.Username,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(a.Cfg.Secret))
	if err != nil {
		return "", err
	}
	ua := c.GetHeader("User-Agent")
	if kind == "" {
		kind = sessionKindWeb
	}
	device := clipText(deviceLabel(ua), 64)
	if kind == sessionKindAPI {
		device = "API 令牌"
	}
	session := models.UserSession{
		UserID:     u.ID,
		TokenID:    claims.ID,
		IP:         clipText(c.ClientIP(), 64),
		UserAgent:  clipText(ua, 255),
		Device:     device,
		LastSeenAt: now,
		ExpiresAt:  expiresAt,
		Kind:       kind,
		Label:      clipText(label, apiTokenLabelMax),
	}
	if err := a.DB.Create(&session).Error; err != nil {
		return "", err
	}
	return token, nil
}

// userFromToken 校验令牌、黑名单与会话记录并加载对应用户。
func (a *API) userFromToken(token string, ctx context.Context) (*models.User, *tokenClaims) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, nil
	}
	var claims tokenClaims
	t, err := jwt.ParseWithClaims(token, &claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("签名算法不匹配")
		}
		return []byte(a.Cfg.Secret), nil
	})
	if err != nil || !t.Valid {
		return nil, nil
	}
	// 同一密钥签发的 qq-state / qq-ticket 不能当作 Bearer token 使用。
	if claims.Type != "" && claims.Type != "access" {
		return nil, &claims
	}
	if a.Cache.IsBlacklisted(ctx, claims.ID) {
		return nil, nil
	}
	var u models.User
	if err := a.DB.First(&u, claims.UserID).Error; err != nil {
		return nil, &claims
	}
	if claims.Epoch != u.AuthEpoch {
		return nil, &claims
	}
	return &u, &claims
}

// userFromRequest 解析并校验请求身份。第二个返回值用于把"未登录"与
// "会话查询失败"分开：后者是 DB 抖动，调用方应回 503 而不是让前端登出。
func (a *API) userFromRequest(c *gin.Context) (*models.User, sessionState) {
	// Authorization: Bearer 优先（脚本、e2e 与 api_test 继续可用），
	// 其次回落到 httpOnly 会话 Cookie（浏览器）。
	raw := ""
	viaCookie := false
	if header := c.GetHeader("Authorization"); strings.HasPrefix(header, "Bearer ") {
		raw = strings.TrimPrefix(header, "Bearer ")
	} else if cookie, err := c.Request.Cookie(authTokenCookie); err == nil {
		raw = cookie.Value
		viaCookie = true
	}
	if raw == "" {
		return nil, sessionInvalid
	}
	u, claims := a.userFromToken(raw, c.Request.Context())
	if u == nil || claims == nil {
		return nil, sessionInvalid
	}
	switch a.checkSession(u, claims) {
	case sessionTransient:
		return nil, sessionTransient
	case sessionInvalid:
		return nil, sessionInvalid
	}
	if viaCookie {
		c.Set("authViaCookie", true)
	}
	c.Set("claims", claims)
	return u, sessionOK
}

// csrfBlocked 对通过 Cookie 完成认证的写请求做来源校验：浏览器会自动携带
// Cookie，第三方页面可以借此冒充用户发起操作，所以非安全方法必须确认请求
// 来自本站。判定与 realtime.go 的 WebSocket Origin 检查一致：Origin 等于请求
// Host，或在 originAllowed 配置的站点地址内。Authorization 头不受影响。
func (a *API) csrfBlocked(c *gin.Context) bool {
	if v, ok := c.Get("authViaCookie"); !ok || v != true {
		return false
	}
	switch c.Request.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	origin := strings.TrimSpace(c.GetHeader("Origin"))
	if origin == "" {
		return false
	}
	if parsed, err := url.Parse(origin); err == nil && strings.EqualFold(parsed.Host, c.Request.Host) {
		return false
	}
	return !originAllowed(a.Cfg, origin)
}

// Auth 返回要求已登录的中间件。
func (a *API) Auth() gin.HandlerFunc {
	return func(c *gin.Context) {
		u, state := a.userFromRequest(c)
		switch state {
		case sessionTransient:
			// DB 抖动不该被前端当成登出，否则全站用户会被一起踢下线。
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{
				"error":     "登录状态暂时无法校验，请稍后重试",
				"transient": true,
			})
			return
		}
		if u == nil {
			fail(c, http.StatusUnauthorized, "请先登录")
			return
		}
		if a.csrfBlocked(c) {
			fail(c, http.StatusForbidden, "跨站请求已被阻止")
			return
		}
		c.Set("user", u)
		c.Next()
	}
}

// OptionalAuth 返回可选认证中间件，匿名请求也会放行。
func (a *API) OptionalAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		u, state := a.userFromRequest(c)
		if state == sessionTransient {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{
				"error":     "登录状态暂时无法校验，请稍后重试",
				"transient": true,
			})
			return
		}
		if u != nil {
			if a.csrfBlocked(c) {
				fail(c, http.StatusForbidden, "跨站请求已被阻止")
				return
			}
			c.Set("user", u)
		}
		c.Next()
	}
}

// SuperAdminOnly 返回仅允许超级管理员访问的中间件。
func (a *API) SuperAdminOnly() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !isSuperAdmin(currentUser(c)) {
			fail(c, http.StatusForbidden, "需要超级管理员权限")
			return
		}
		c.Next()
	}
}

// StaffOnly 返回仅允许管理员或编辑访问的中间件。
func (a *API) StaffOnly() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !isStaff(currentUser(c)) {
			fail(c, http.StatusForbidden, "只有管理员可以发布内容")
			return
		}
		c.Next()
	}
}

// currentUser 取出认证中间件写入的当前用户。
func currentUser(c *gin.Context) *models.User {
	v, ok := c.Get("user")
	if !ok {
		return nil
	}
	u, _ := v.(*models.User)
	return u
}

// currentClaims 取出认证中间件写入的令牌声明。
func currentClaims(c *gin.Context) *tokenClaims {
	v, ok := c.Get("claims")
	if !ok {
		return nil
	}
	claims, _ := v.(*tokenClaims)
	return claims
}

// paramID 解析路径参数 id，非法时直接返回 400。
func paramID(c *gin.Context) (uint, bool) {
	return parseParam(c, "id")
}

// parseParam 解析指定路径参数为正整数 ID。
func parseParam(c *gin.Context, name string) (uint, bool) {
	id, err := strconv.ParseUint(c.Param(name), 10, 64)
	if err != nil || id == 0 {
		bad(c, "参数错误")
		return 0, false
	}
	return uint(id), true
}

// ErrPasswordTooLong 表示密码超过 bcrypt 的 72 字节上限，属于用户输入问题而非服务端故障。
var ErrPasswordTooLong = errors.New("密码超过 72 字节上限")

// passwordHashError 把密码哈希错误映射成合适的响应，返回 true 表示已经写过响应。
func passwordHashError(c *gin.Context, err error) bool {
	if errors.Is(err, ErrPasswordTooLong) {
		bad(c, "密码过长，最多 72 字节")
		return true
	}
	return false
}

// hashPassword 使用 bcrypt 生成密码哈希。
func hashPassword(pwd string) (string, error) {
	// 入口校验按字符数做，25 个汉字就是 75 字节，这里必须再按 bcrypt 的字节上限挡一次。
	if len(pwd) > 72 {
		return "", ErrPasswordTooLong
	}
	b, err := bcrypt.GenerateFromPassword([]byte(pwd), bcrypt.DefaultCost)
	return string(b), err
}

// checkPassword 校验明文密码与哈希是否匹配。
func checkPassword(hash, pwd string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pwd)) == nil
}

// validEmail 判断邮箱格式是否有效。
func validEmail(s string) bool {
	if s == "" {
		return true
	}
	_, err := mail.ParseAddress(s)
	return err == nil
}

// runeLen 返回字符串的字符数。
func runeLen(s string) int { return utf8.RuneCountInString(s) }

// trim 去除首尾空白。
func trim(s string) string { return strings.TrimSpace(s) }

// likePattern 转义 LIKE 通配符并包装为模糊匹配模式。
func likePattern(s string) string {
	s = strings.ReplaceAll(s, "!", "!!")
	s = strings.ReplaceAll(s, "%", "!%")
	s = strings.ReplaceAll(s, "_", "!_")
	return "%" + s + "%"
}

// isSuperAdmin 判断用户是否为超级管理员。
func isSuperAdmin(u *models.User) bool {
	return u != nil && u.Role == models.RoleSuperAdmin
}

// isStaff 判断用户是否为管理员或编辑。
func isStaff(u *models.User) bool {
	return u != nil && (u.Role == models.RoleSuperAdmin || u.Role == models.RoleAdmin)
}

// canEdit 判断用户是否有权编辑指定文档。
func canEdit(u *models.User, d *models.Document) bool {
	return u != nil && (d.AuthorID == u.ID || isSuperAdmin(u))
}
