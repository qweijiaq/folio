package handlers

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// deviceLabel 从 User-Agent 提取设备与浏览器名称。
func deviceLabel(ua string) string {
	lower := strings.ToLower(ua)
	browser := ""
	switch {
	case strings.Contains(lower, "edg/"):
		browser = "Edge"
	case strings.Contains(lower, "opr/") || strings.Contains(lower, "opera"):
		browser = "Opera"
	case strings.Contains(lower, "chrome/") || strings.Contains(lower, "crios/"):
		browser = "Chrome"
	case strings.Contains(lower, "firefox/"):
		browser = "Firefox"
	case strings.Contains(lower, "safari/"):
		browser = "Safari"
	case strings.Contains(lower, "curl/"):
		browser = "curl"
	}
	osName := ""
	switch {
	case strings.Contains(lower, "iphone"):
		osName = "iPhone"
	case strings.Contains(lower, "ipad"):
		osName = "iPad"
	case strings.Contains(lower, "android"):
		osName = "Android"
	case strings.Contains(lower, "windows"):
		osName = "Windows"
	case strings.Contains(lower, "mac os") || strings.Contains(lower, "macintosh"):
		osName = "macOS"
	case strings.Contains(lower, "linux"):
		osName = "Linux"
	}
	if browser == "" && osName == "" {
		return "未知设备"
	}
	if browser == "" {
		return osName
	}
	if osName == "" {
		return browser
	}
	return browser + " · " + osName
}

// sessionState 是会话校验的三种结果。
type sessionState int

const (
	// sessionOK 会话有效。
	sessionOK sessionState = iota
	// sessionInvalid 会话确实失效：查不到行、已撤销、已过期或用户不匹配 → 401。
	sessionInvalid
	// sessionTransient 查询本身出错（DB 抖动）→ 503，不能当登出处理。
	sessionTransient
)

// checkSession 查询会话有效性。区分"确实没有这条会话"与"查询失败"：
// 前者是真 401，后者是 DB 抖动，若一并按 401 处理会让全站在抖动时被登出。
//
// 查不到会话行时一律拒绝（fail-closed）：db.CleanupSessions 会删除撤销超过七天的
// 会话行，如果在这里自动补建会话，已经撤销的 30 天 token 会重新生效。
func (a *API) checkSession(u *models.User, claims *tokenClaims) sessionState {
	if claims == nil || claims.ID == "" {
		return sessionInvalid
	}
	var session models.UserSession
	err := a.DB.Where("token_id = ?", claims.ID).First(&session).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return sessionInvalid
	}
	if err != nil {
		log.Printf("查询登录会话失败 token_id=%s: %v", claims.ID, err)
		return sessionTransient
	}
	if session.UserID != u.ID || session.RevokedAt != nil || time.Now().After(session.ExpiresAt) {
		return sessionInvalid
	}
	if time.Since(session.LastSeenAt) > time.Minute {
		a.DB.Model(&models.UserSession{}).Where("id = ?", session.ID).UpdateColumn("last_seen_at", time.Now())
	}
	return sessionOK
}

// sessionPayload 组装会话展示信息并标注当前会话。
func sessionPayload(session models.UserSession, currentTokenID string) gin.H {
	return gin.H{
		"id":         session.ID,
		"ip":         session.IP,
		"userAgent":  session.UserAgent,
		"device":     session.Device,
		"kind":       session.Kind,
		"label":      session.Label,
		"current":    session.TokenID == currentTokenID,
		"lastSeenAt": session.LastSeenAt,
		"createdAt":  session.CreatedAt,
		"expiresAt":  session.ExpiresAt,
	}
}

// sessionValidByTokenID 供长连接复用：只查黑名单与会话行，不依赖 gin 上下文。
func (a *API) sessionValidByTokenID(ctx context.Context, userID uint, tokenID string) bool {
	if tokenID == "" {
		return false
	}
	if a.Cache.IsBlacklisted(ctx, tokenID) {
		return false
	}
	var session models.UserSession
	if err := a.DB.Where("token_id = ?", tokenID).First(&session).Error; err != nil {
		return false
	}
	return session.UserID == userID && session.RevokedAt == nil && time.Now().Before(session.ExpiresAt)
}

// MySessions 返回当前用户的活跃会话。
func (a *API) MySessions(c *gin.Context) {
	me := currentUser(c)
	claims := currentClaims(c)
	currentTokenID := ""
	if claims != nil {
		currentTokenID = claims.ID
	}
	var sessions []models.UserSession
	if err := a.DB.Where("user_id = ? AND revoked_at IS NULL AND expires_at > ? AND (kind IS NULL OR kind <> ?)", me.ID, time.Now(), sessionKindAPI).
		Order("last_seen_at DESC, id DESC").Find(&sessions).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取登录设备失败")
		return
	}
	items := make([]gin.H, 0, len(sessions))
	for _, session := range sessions {
		items = append(items, sessionPayload(session, currentTokenID))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// SessionRevoke 撤销指定会话并断开对应连接。
func (a *API) SessionRevoke(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	me := currentUser(c)
	claims := currentClaims(c)
	var session models.UserSession
	if err := a.DB.Where("id = ? AND user_id = ?", id, me.ID).First(&session).Error; err != nil {
		fail(c, http.StatusNotFound, "登录会话不存在")
		return
	}
	if session.RevokedAt == nil {
		// 撤销是安全操作：写失败还返回 ok，会让用户以为设备已下线。
		if err := a.DB.Model(&session).UpdateColumn("revoked_at", time.Now()).Error; err != nil {
			fail(c, http.StatusInternalServerError, "撤销会话失败")
			return
		}
	}
	current := claims != nil && claims.ID == session.TokenID
	if current {
		a.Hub.disconnectToken(me.ID, session.TokenID)
		if claims != nil && claims.ExpiresAt != nil {
			_ = a.Cache.Blacklist(c.Request.Context(), claims.ID, time.Until(claims.ExpiresAt.Time))
		}
	} else {
		a.Hub.disconnectToken(me.ID, session.TokenID)
		_ = a.Cache.Blacklist(c.Request.Context(), session.TokenID, time.Until(session.ExpiresAt))
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "current": current})
}

// SessionsRevokeOthers 撤销除当前会话外的所有会话。
func (a *API) SessionsRevokeOthers(c *gin.Context) {
	me := currentUser(c)
	claims := currentClaims(c)
	if claims == nil {
		fail(c, http.StatusUnauthorized, "请先登录")
		return
	}
	var targets []models.UserSession
	if err := a.DB.Select("id", "token_id", "expires_at").
		Where("user_id = ? AND token_id <> ? AND revoked_at IS NULL AND (kind IS NULL OR kind <> ?)", me.ID, claims.ID, sessionKindAPI).
		Find(&targets).Error; err != nil {
		fail(c, http.StatusInternalServerError, "退出其他设备失败")
		return
	}
	result := a.DB.Model(&models.UserSession{}).
		Where("user_id = ? AND token_id <> ? AND revoked_at IS NULL AND (kind IS NULL OR kind <> ?)", me.ID, claims.ID, sessionKindAPI).
		UpdateColumn("revoked_at", time.Now())
	if result.Error != nil {
		fail(c, http.StatusInternalServerError, "退出其他设备失败")
		return
	}
	for _, session := range targets {
		_ = a.Cache.Blacklist(c.Request.Context(), session.TokenID, time.Until(session.ExpiresAt))
	}
	a.Hub.disconnectExcept(me.ID, claims.ID)
	c.JSON(http.StatusOK, gin.H{"ok": true, "revoked": result.RowsAffected})
}

// revokeAllUserSessions 让用户所有旧 token 失效，包括没有会话记录的旧版 token。
func (a *API) revokeAllUserSessions(userID uint) error {
	return a.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.User{}).Where("id = ?", userID).
			UpdateColumn("auth_epoch", gorm.Expr("auth_epoch + 1")).Error; err != nil {
			return err
		}
		return tx.Model(&models.UserSession{}).
			Where("user_id = ? AND revoked_at IS NULL", userID).
			UpdateColumn("revoked_at", time.Now()).Error
	})
}

// SessionsRevokeAll 撤销当前用户的全部会话。
func (a *API) SessionsRevokeAll(c *gin.Context) {
	me := currentUser(c)
	if err := a.revokeAllUserSessions(me.ID); err != nil {
		fail(c, http.StatusInternalServerError, "退出所有设备失败")
		return
	}
	a.Hub.disconnectAll(me.ID)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
