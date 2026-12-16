package handlers

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_]{2,20}$`)

type userBrief struct {
	ID        uint      `json:"id"`
	Username  string    `json:"username"`
	Nickname  string    `json:"nickname"`
	Bio       string    `json:"bio"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
}

// toBrief 将用户模型转为对外精简信息，避免泄露敏感字段。
func toBrief(u models.User) userBrief {
	return userBrief{
		ID:        u.ID,
		Username:  u.Username,
		Nickname:  u.Nickname,
		Bio:       u.Bio,
		Role:      u.Role,
		CreatedAt: u.CreatedAt,
	}
}

// countsFor 汇总用户的文章、文档与私人收藏计数。
func (a *API) countsFor(u *models.User) gin.H {
	return a.countsForUser(u, true, nil)
}

// countsForUser 只为本人或管理视角统计私密文档，公开主页不返回收藏数。
// 非本人视角除了直接私密的文档，还要按列表页同款的 hiddenDocIDs 口径排除
// "挂在私密父级下继承不可见"的公开子文档；可见性索引失败时 hiddenDocIDs
// 返回全部文档（fail-closed），计数相应归零——宁可少报也不泄漏私密规模。
func (a *API) countsForUser(u *models.User, includePrivate bool, viewer *models.User) gin.H {
	// 本人视角（/api/session、/api/me 的高频路径）不涉及可见性过滤：
	// 三个计数合并到一条 SQL。
	if includePrivate {
		var row struct {
			Articles  int64
			Docs      int64
			Favorites int64
		}
		err := a.DB.Raw(`SELECT
			(SELECT COUNT(*) FROM documents WHERE author_id = ? AND kind = ? AND status = ?) AS articles,
			(SELECT COUNT(*) FROM documents WHERE author_id = ? AND kind = ? AND status = ?) AS docs,
			(SELECT COUNT(*) FROM favorites WHERE user_id = ?) AS favorites`,
			u.ID, models.KindArticle, models.StatusPublished,
			u.ID, models.KindDoc, models.StatusPublished,
			u.ID).Scan(&row).Error
		if err == nil {
			return gin.H{
				"articles":  row.Articles,
				"docs":      row.Docs,
				"favorites": row.Favorites,
			}
		}
	}
	var articles, docs int64
	a.DB.Model(&models.Document{}).Where("author_id = ? AND kind = ? AND status = ?", u.ID, models.KindArticle, models.StatusPublished).Count(&articles)
	docQuery := a.DB.Model(&models.Document{}).Where("author_id = ? AND kind = ? AND status = ?", u.ID, models.KindDoc, models.StatusPublished)
	if !includePrivate {
		hidden := a.hiddenDocIDs(viewer)
		docQuery = docQuery.Where("private = ?", false)
		if len(hidden) > 0 {
			docQuery = docQuery.Where("id NOT IN ?", hidden)
		}
	}
	docQuery.Count(&docs)
	counts := gin.H{
		"articles": articles,
		"docs":     docs,
	}
	if includePrivate {
		var favorites int64
		a.DB.Model(&models.Favorite{}).Where("user_id = ?", u.ID).Count(&favorites)
		counts["favorites"] = favorites
	}
	return counts
}

// mePayload 组装当前登录用户的信息与计数。
func (a *API) mePayload(u *models.User) gin.H {
	return gin.H{
		"id":        u.ID,
		"username":  u.Username,
		"nickname":  u.Nickname,
		"email":     u.Email,
		"bio":       u.Bio,
		"role":      u.Role,
		"createdAt": u.CreatedAt,
		"counts":    a.countsFor(u),
	}
}

// Register 处理账号注册并签发登录会话。
func (a *API) Register(c *gin.Context) {
	var in struct {
		Username    string `json:"username"`
		Nickname    string `json:"nickname"`
		Email       string `json:"email"`
		Password    string `json:"password"`
		Code        string `json:"code"`
		Invite      string `json:"invite"`
		CaptchaID   string `json:"captchaId"`
		CaptchaCode string `json:"captchaCode"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	if ok, retry := a.Limiter.Allow(ipRateKey("register", c.ClientIP()), 5, 10*time.Minute); !ok {
		tooMany(c, retry)
		return
	}
	in.Invite = trim(in.Invite)
	var invite *models.InviteCode
	if in.Invite != "" {
		found, err := a.findValidInvite(in.Invite)
		if err != nil {
			bad(c, err.Error())
			return
		}
		invite = found
	}
	if !a.allowRegistration() && invite == nil {
		fail(c, http.StatusForbidden, "站点暂未开放注册，请使用邀请链接")
		return
	}
	in.Username = trim(in.Username)
	in.Nickname = trim(in.Nickname)
	in.Email = normalizeEmail(in.Email)
	if !usernamePattern.MatchString(in.Username) {
		bad(c, "用户名需为 2-20 位字母、数字或下划线")
		return
	}
	if runeLen(in.Password) < 6 || runeLen(in.Password) > 64 {
		bad(c, "密码长度需在 6-64 位之间")
		return
	}
	if a.emailEnabled() {
		if in.Email == "" {
			bad(c, "请填写邮箱并获取验证码")
			return
		}
		if !strings.Contains(in.Email, "@") || !validEmail(in.Email) {
			bad(c, "邮箱格式不正确")
			return
		}
	} else if in.Email != "" && !validEmail(in.Email) {
		bad(c, "邮箱格式不正确")
		return
	}
	if in.Nickname == "" {
		in.Nickname = in.Username
	}
	if runeLen(in.Nickname) > 24 {
		bad(c, "昵称最多 24 个字符")
		return
	}
	var exists int64
	a.DB.Model(&models.User{}).Where("lower(username) = lower(?)", in.Username).Count(&exists)
	if exists > 0 {
		bad(c, "用户名已被占用")
		return
	}
	if in.Email != "" {
		var emailUsed int64
		a.DB.Model(&models.User{}).Where("lower(email) = ?", in.Email).Count(&emailUsed)
		if emailUsed > 0 {
			bad(c, "该邮箱已被使用")
			return
		}
	}
	if a.emailEnabled() {
		if err := a.consumeEmailCode(in.Email, emailPurposeRegister, in.Code); err != nil {
			bad(c, err.Error())
			return
		}
	} else if !a.requireCaptcha(c, in.CaptchaID, in.CaptchaCode) {
		return
	}
	// 统计失败不能当成“第一个用户”，否则会误发超级管理员。
	var total int64
	if err := a.DB.Model(&models.User{}).Count(&total).Error; err != nil {
		fail(c, http.StatusInternalServerError, "注册失败")
		return
	}
	role := models.RoleUser
	if total == 0 {
		role = models.RoleSuperAdmin
	}
	hash, err := hashPassword(in.Password)
	if err != nil {
		if passwordHashError(c, err) {
			return
		}
		fail(c, http.StatusInternalServerError, "注册失败")
		return
	}
	u := models.User{
		Username: in.Username,
		Nickname: in.Nickname,
		Email:    in.Email,
		Password: hash,
		Role:     role,
	}
	// 邀请码消耗与账号创建必须同时成功或同时回滚，否则邀请码会被白白用掉。
	errInviteUsed := errors.New("邀请码已被使用")
	err = a.DB.Transaction(func(tx *gorm.DB) error {
		if invite != nil {
			result := tx.Model(&models.InviteCode{}).
				Where("id = ? AND used_at IS NULL", invite.ID).
				UpdateColumn("used_at", time.Now())
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				return errInviteUsed
			}
		}
		if err := tx.Create(&u).Error; err != nil {
			return err
		}
		if invite != nil {
			if err := tx.Model(invite).UpdateColumn("used_by", u.ID).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, errInviteUsed) {
			bad(c, "邀请码已被使用")
			return
		}
		fail(c, http.StatusInternalServerError, "注册失败")
		return
	}
	method := map[bool]string{true: "邮箱验证码", false: "用户名密码"}[a.emailEnabled()]
	if invite != nil {
		method = "邀请码"
	}
	a.recordLog(c, &u, "注册账号", "user", u.ID, "注册方式："+method)
	token, err := a.issueToken(c, &u)
	if err != nil {
		fail(c, http.StatusInternalServerError, "登录失败")
		return
	}
	a.setAuthCookie(c, token)
	c.JSON(http.StatusCreated, gin.H{"token": token, "user": a.mePayload(&u)})
}

// Login 校验凭证与验证码后登录。
func (a *API) Login(c *gin.Context) {
	var in struct {
		Username    string `json:"username"`
		Password    string `json:"password"`
		CaptchaID   string `json:"captchaId"`
		CaptchaCode string `json:"captchaCode"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	if !a.requireCaptcha(c, in.CaptchaID, in.CaptchaCode) {
		return
	}
	username := trim(in.Username)
	ipKey := ipRateKey("login", c.ClientIP())
	if ok, retry := a.Limiter.Allow(ipKey, 20, 5*time.Minute); !ok {
		tooMany(c, retry)
		return
	}
	userKey := ""
	if username != "" {
		userKey = "login:user:" + strings.ToLower(username)
		if ok, retry := a.Limiter.Allow(userKey, 10, 5*time.Minute); !ok {
			tooMany(c, retry)
			return
		}
	}
	var u models.User
	if err := a.DB.Where("lower(username) = lower(?)", username).First(&u).Error; err != nil {
		fail(c, http.StatusUnauthorized, "用户名或密码错误")
		return
	}
	if !checkPassword(u.Password, in.Password) {
		fail(c, http.StatusUnauthorized, "用户名或密码错误")
		return
	}
	a.Limiter.Reset(userKey)
	now := time.Now()
	a.DB.Model(&u).UpdateColumn("last_login_at", now)
	a.recordLog(c, &u, "登录", "user", u.ID, "用户名密码登录")
	token, err := a.issueToken(c, &u)
	if err != nil {
		fail(c, http.StatusInternalServerError, "登录失败")
		return
	}
	a.setAuthCookie(c, token)
	c.JSON(http.StatusOK, gin.H{"token": token, "user": a.mePayload(&u)})
}

// Logout 注销当前会话并清理 Cookie。
func (a *API) Logout(c *gin.Context) {
	if claims := currentClaims(c); claims != nil {
		if me := currentUser(c); me != nil {
			now := time.Now()
			a.DB.Model(&models.UserSession{}).Where("token_id = ? AND user_id = ?", claims.ID, me.ID).UpdateColumn("revoked_at", now)
			a.Hub.disconnectToken(me.ID, claims.ID)
		}
		if claims.ExpiresAt != nil {
			ttl := time.Until(claims.ExpiresAt.Time)
			_ = a.Cache.Blacklist(c.Request.Context(), claims.ID, ttl)
		}
	}
	a.clearAuthCookie(c)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// Me 返回当前登录用户信息。
func (a *API) Me(c *gin.Context) {
	u := currentUser(c)
	var count int64
	if err := a.DB.Model(&models.DocAccessRequest{}).Where("requester_id = ?", u.ID).Count(&count).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取授权失败")
		return
	}
	user := a.mePayload(u)
	user["hasAccessHistory"] = count > 0
	c.JSON(http.StatusOK, gin.H{"user": user})
}

// Session 是前端首屏探活用的可选鉴权接口：未登录返回 200 + user:null。
// 和 /me 的区别只在于不 401——/me 保留给"必须已登录"的语义。
func (a *API) Session(c *gin.Context) {
	u := currentUser(c)
	if u == nil {
		c.JSON(http.StatusOK, gin.H{"user": nil})
		return
	}
	a.Me(c)
}

// MeUpdate 更新当前用户资料。
func (a *API) MeUpdate(c *gin.Context) {
	u := currentUser(c)
	var in struct {
		Nickname string `json:"nickname"`
		Bio      string `json:"bio"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	in.Nickname = trim(in.Nickname)
	in.Bio = trim(in.Bio)
	if runeLen(in.Nickname) < 1 || runeLen(in.Nickname) > 24 {
		bad(c, "昵称长度需在 1-24 个字符之间")
		return
	}
	if runeLen(in.Bio) > 120 {
		bad(c, "简介最多 120 个字符")
		return
	}
	if err := a.DB.Model(u).Updates(map[string]any{
		"nickname": in.Nickname,
		"bio":      in.Bio,
	}).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存失败")
		return
	}
	a.DB.First(u, u.ID)
	c.JSON(http.StatusOK, gin.H{"user": a.mePayload(u)})
}

// MePassword 校验旧密码并更新密码。
func (a *API) MePassword(c *gin.Context) {
	u := currentUser(c)
	var in struct {
		OldPassword string `json:"oldPassword"`
		NewPassword string `json:"newPassword"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	if !checkPassword(u.Password, in.OldPassword) {
		bad(c, "原密码不正确")
		return
	}
	if runeLen(in.NewPassword) < 6 || runeLen(in.NewPassword) > 64 {
		bad(c, "新密码长度需在 6-64 位之间")
		return
	}
	hash, err := hashPassword(in.NewPassword)
	if err != nil {
		if passwordHashError(c, err) {
			return
		}
		fail(c, http.StatusInternalServerError, "修改失败")
		return
	}
	if err := a.DB.Model(u).UpdateColumn("password", hash).Error; err != nil {
		fail(c, http.StatusInternalServerError, "修改失败")
		return
	}
	if claims := currentClaims(c); claims != nil {
		now := time.Now()
		a.DB.Model(&models.UserSession{}).
			Where("user_id = ? AND token_id <> ? AND revoked_at IS NULL", u.ID, claims.ID).
			UpdateColumn("revoked_at", now)
		a.Hub.disconnectExcept(u.ID, claims.ID)
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// UserSearch 按关键词搜索用户。
func (a *API) UserSearch(c *gin.Context) {
	q := trim(c.Query("q"))
	if q == "" {
		c.JSON(http.StatusOK, gin.H{"items": []userBrief{}})
		return
	}
	like := likePattern(q)
	var users []models.User
	a.DB.Select("id", "username", "nickname", "bio", "role", "created_at").
		Where(`username LIKE ? ESCAPE '!' OR nickname LIKE ? ESCAPE '!'`, like, like).
		Order("id ASC").Limit(10).Find(&users)
	items := make([]userBrief, 0, len(users))
	for _, u := range users {
		items = append(items, toBrief(u))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// UserProfile 返回指定用户的公开主页信息。
func (a *API) UserProfile(c *gin.Context) {
	username := c.Param("username")
	var u models.User
	if err := a.DB.Where("lower(username) = lower(?)", username).First(&u).Error; err != nil {
		fail(c, http.StatusNotFound, "用户不存在")
		return
	}
	viewer := currentUser(c)
	isSelf := viewer != nil && viewer.ID == u.ID
	setting := a.userSetting(u.ID)
	counts := a.countsForUser(&u, isSelf || isSuperAdmin(viewer), viewer)
	delete(counts, "favorites")
	payload := gin.H{
		"user":     toBrief(u),
		"counts":   counts,
		"settings": publicUserSettings(setting),
		"isSelf":   isSelf,
	}
	if isSelf || isSuperAdmin(viewer) {
		payload["email"] = u.Email
	}
	c.JSON(http.StatusOK, payload)
}
