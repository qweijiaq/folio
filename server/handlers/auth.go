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
	"gorm.io/gorm/clause"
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

func (a *API) countsFor(u *models.User) gin.H {
	return a.countsForUser(u, true, nil)
}

// countsForUser 对访客隐藏私密文档及其收藏数量；作者本人和超管仍然看到完整计数。
// 非本人视角除了直接私密的文档，还要按列表页同款的 hiddenDocIDs 口径排除
// "挂在私密父级下继承不可见"的公开子文档；可见性索引失败时 hiddenDocIDs
// 返回全部文档（fail-closed），计数相应归零——宁可少报也不泄漏私密规模。
func (a *API) countsForUser(u *models.User, includePrivate bool, viewer *models.User) gin.H {
	var articles, docs, favorites, followers, following int64
	a.DB.Model(&models.Document{}).Where("author_id = ? AND kind = ? AND status = ?", u.ID, models.KindArticle, models.StatusPublished).Count(&articles)
	docQuery := a.DB.Model(&models.Document{}).Where("author_id = ? AND kind = ? AND status = ?", u.ID, models.KindDoc, models.StatusPublished)
	favQuery := a.DB.Model(&models.Favorite{}).Where("user_id = ?", u.ID)
	if !includePrivate {
		hidden := a.hiddenDocIDs(viewer)
		docQuery = docQuery.Where("private = ?", false)
		// 收藏计数与公开收藏列表（PublicFavorites）同口径：列表 JOIN documents 时要求
		// status = published，这里用同样的 IN 子查询收窄，避免"收藏了但已转草稿/下架"的
		// 文档让主页角标数大于访客实际能看到的条数。
		favQuery = favQuery.Where("doc_id IN (?)", a.DB.Model(&models.Document{}).Select("id").Where("status = ?", models.StatusPublished))
		if len(hidden) > 0 {
			docQuery = docQuery.Where("id NOT IN ?", hidden)
			favQuery = favQuery.Where("doc_id NOT IN ?", hidden)
		}
		// 索引彻底失败到 hidden 为空时，仍要挡住直接私密的收藏对象。
		favQuery = favQuery.Where("doc_id NOT IN (?)", a.DB.Model(&models.Document{}).Select("id").Where("private = ?", true))
	}
	docQuery.Count(&docs)
	favQuery.Count(&favorites)
	a.DB.Model(&models.Follow{}).Where("followee_id = ?", u.ID).Count(&followers)
	a.DB.Model(&models.Follow{}).Where("follower_id = ?", u.ID).Count(&following)
	return gin.H{
		"articles":  articles,
		"docs":      docs,
		"favorites": favorites,
		"followers": followers,
		"following": following,
	}
}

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
	_, _ = a.ensureDefaultFolder(u.ID)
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

func (a *API) Me(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"user": a.mePayload(currentUser(c))})
}

// Session 是前端首屏探活用的可选鉴权接口：未登录返回 200 + user:null。
// 和 /me 的区别只在于不 401——/me 保留给"必须已登录"的语义。
func (a *API) Session(c *gin.Context) {
	u := currentUser(c)
	if u == nil {
		c.JSON(http.StatusOK, gin.H{"user": nil})
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": a.mePayload(u)})
}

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

func (a *API) UserProfile(c *gin.Context) {
	username := c.Param("username")
	var u models.User
	if err := a.DB.Where("lower(username) = lower(?)", username).First(&u).Error; err != nil {
		fail(c, http.StatusNotFound, "用户不存在")
		return
	}
	viewer := currentUser(c)
	isSelf := viewer != nil && viewer.ID == u.ID
	isFollowing := false
	if viewer != nil && !isSelf {
		var n int64
		a.DB.Model(&models.Follow{}).Where("follower_id = ? AND followee_id = ?", viewer.ID, u.ID).Count(&n)
		isFollowing = n > 0
	}
	setting := a.userSetting(u.ID)
	counts := a.countsForUser(&u, isSelf || isSuperAdmin(viewer), viewer)
	if !isSelf && !isSuperAdmin(viewer) {
		if !setting.OpenFollow {
			counts["following"] = int64(0)
		}
		if !setting.OpenFans {
			counts["followers"] = int64(0)
		}
		if !setting.OpenCollect {
			counts["favorites"] = int64(0)
		}
	}
	var topDoc *models.Document
	if setting.FeaturedDocID != nil {
		var doc models.Document
		if err := a.DB.Preload("Category").Preload("Author", func(db *gorm.DB) *gorm.DB {
			return db.Select("id", "username", "nickname", "bio", "role", "created_at")
		}).Where("id = ? AND author_id = ? AND kind = ? AND status = ?",
			*setting.FeaturedDocID, u.ID, models.KindArticle, models.StatusPublished).First(&doc).Error; err == nil {
			doc.Content = ""
			topDoc = &doc
		}
	}
	payload := gin.H{
		"user":        toBrief(u),
		"counts":      counts,
		"settings":    publicUserSettings(setting),
		"identity":    identitySettings(setting),
		"isSelf":      isSelf,
		"isFollowing": isFollowing,
		"topDoc":      topDoc,
	}
	if isSelf || isSuperAdmin(viewer) {
		payload["email"] = u.Email
	}
	c.JSON(http.StatusOK, payload)
}

// peopleList 渲染一页用户关系列表。ids 已由调用方按页从数据库取出，
// 这里用三次批量查询补齐用户、文档数与关注状态，不再逐个用户发 SQL。
func (a *API) peopleList(c *gin.Context, ids []uint, total int64) {
	page, size := pageParams(c)
	viewer := currentUser(c)
	items := make([]gin.H, 0, len(ids))
	if len(ids) == 0 {
		c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page, "pageSize": size})
		return
	}
	var users []models.User
	if err := a.DB.Select("id", "username", "nickname", "bio", "role", "created_at").Where("id IN ?", ids).
		Find(&users).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}
	usersByID := make(map[uint]models.User, len(users))
	for _, u := range users {
		usersByID[u.ID] = u
	}
	var countRows []struct {
		AuthorID uint
		Total    int64
	}
	a.DB.Model(&models.Document{}).Select("author_id, COUNT(*) AS total").
		Where("author_id IN ? AND status = ? AND private = ? AND kind IN ?", ids, models.StatusPublished, false, models.CoreKinds()).
		Group("author_id").Scan(&countRows)
	docCounts := make(map[uint]int64, len(countRows))
	for _, row := range countRows {
		docCounts[row.AuthorID] = row.Total
	}
	following := map[uint]bool{}
	if viewer != nil {
		var followeeIDs []uint
		a.DB.Model(&models.Follow{}).Where("follower_id = ? AND followee_id IN ?", viewer.ID, ids).
			Pluck("followee_id", &followeeIDs)
		for _, id := range followeeIDs {
			following[id] = true
		}
	}
	for _, id := range ids {
		u, ok := usersByID[id]
		if !ok {
			continue
		}
		isFollowing := false
		if viewer != nil && viewer.ID != u.ID {
			isFollowing = following[u.ID]
		}
		items = append(items, gin.H{
			"user":        toBrief(u),
			"docCount":    docCounts[u.ID],
			"isFollowing": isFollowing,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page, "pageSize": size})
}

func (a *API) Followers(c *gin.Context) {
	var u models.User
	if err := a.DB.Where("lower(username) = lower(?)", c.Param("username")).First(&u).Error; err != nil {
		fail(c, http.StatusNotFound, "用户不存在")
		return
	}
	viewer := currentUser(c)
	if (viewer == nil || (viewer.ID != u.ID && !isSuperAdmin(viewer))) && !a.userSetting(u.ID).OpenFans {
		page, size := pageParams(c)
		c.JSON(http.StatusOK, gin.H{"items": []gin.H{}, "total": 0, "page": page, "pageSize": size, "hidden": true})
		return
	}
	// 分页与 total 交给数据库，避免把大 V 的全部关系行读进内存。
	page, size := pageParams(c)
	var total int64
	if err := a.DB.Model(&models.Follow{}).Where("followee_id = ?", u.ID).Count(&total).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}
	var ids []uint
	if err := a.DB.Model(&models.Follow{}).Where("followee_id = ?", u.ID).
		Order("id DESC").Offset((page-1)*size).Limit(size).Pluck("follower_id", &ids).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}
	a.peopleList(c, ids, total)
}

func (a *API) Following(c *gin.Context) {
	var u models.User
	if err := a.DB.Where("lower(username) = lower(?)", c.Param("username")).First(&u).Error; err != nil {
		fail(c, http.StatusNotFound, "用户不存在")
		return
	}
	viewer := currentUser(c)
	if (viewer == nil || (viewer.ID != u.ID && !isSuperAdmin(viewer))) && !a.userSetting(u.ID).OpenFollow {
		page, size := pageParams(c)
		c.JSON(http.StatusOK, gin.H{"items": []gin.H{}, "total": 0, "page": page, "pageSize": size, "hidden": true})
		return
	}
	page, size := pageParams(c)
	var total int64
	if err := a.DB.Model(&models.Follow{}).Where("follower_id = ?", u.ID).Count(&total).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}
	var ids []uint
	if err := a.DB.Model(&models.Follow{}).Where("follower_id = ?", u.ID).
		Order("id DESC").Offset((page-1)*size).Limit(size).Pluck("followee_id", &ids).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}
	a.peopleList(c, ids, total)
}

func (a *API) FollowUser(c *gin.Context)   { a.follow(c, true) }
func (a *API) UnfollowUser(c *gin.Context) { a.follow(c, false) }

func (a *API) follow(c *gin.Context, on bool) {
	me := currentUser(c)
	var target models.User
	if err := a.DB.Where("lower(username) = lower(?)", c.Param("username")).First(&target).Error; err != nil {
		fail(c, http.StatusNotFound, "用户不存在")
		return
	}
	if target.ID == me.ID {
		bad(c, "不能关注自己")
		return
	}
	if on {
		// 幂等写入：重复关注不报错、也不重复发通知；真正的写库失败必须让用户看到。
		res := a.DB.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "follower_id"}, {Name: "followee_id"}},
			DoNothing: true,
		}).Create(&models.Follow{FollowerID: me.ID, FolloweeID: target.ID})
		if res.Error != nil {
			fail(c, http.StatusInternalServerError, "关注失败")
			return
		}
		if res.RowsAffected > 0 {
			a.notify(c, target.ID, me.ID, models.NotifyFollow, nil, "")
		}
	} else {
		a.DB.Where("follower_id = ? AND followee_id = ?", me.ID, target.ID).Delete(&models.Follow{})
		a.DB.Where("user_id = ? AND actor_id = ? AND type = ?", target.ID, me.ID, models.NotifyFollow).Delete(&models.Notification{})
	}
	var followers int64
	a.DB.Model(&models.Follow{}).Where("followee_id = ?", target.ID).Count(&followers)
	c.JSON(http.StatusOK, gin.H{"following": on, "followers": followers})
}
