package handlers

import (
	"net/http"
	"time"

	"folio/server/models"

	"github.com/gin-gonic/gin"
)

// 长期 API 令牌：给脚本或外部工具（如 illustrated-book）用 Bearer 调接口。
//
// 和网页登录会话共用 UserSession 表与校验逻辑（userFromRequest → checkSession），
// 只是 Kind 标成 api、带一个人读的 Label、有效期更长。这样吊销走同一套设备列表，
// 不需要另建一套令牌表和鉴权链路。

const (
	sessionKindWeb = "web"
	sessionKindAPI = "api"
	// API 令牌默认一年；上限两年，避免「永不过期」的令牌泄漏后无法收口。
	apiTokenDefaultDays = 365
	apiTokenMaxDays     = 730
	apiTokenLabelMax    = 64
)

// apiTokenPayload 不含 token 明文：明文只在创建时返回一次。
func apiTokenPayload(s models.UserSession) gin.H {
	return gin.H{
		"id":        s.ID,
		"label":     s.Label,
		"createdAt": s.CreatedAt,
		"expiresAt": s.ExpiresAt,
		"lastSeen":  s.LastSeenAt,
	}
}

// APITokenList 列出当前用户的 API 令牌。
func (a *API) APITokenList(c *gin.Context) {
	me := currentUser(c)
	var rows []models.UserSession
	if err := a.DB.Where("user_id = ? AND kind = ? AND revoked_at IS NULL", me.ID, sessionKindAPI).
		Order("id DESC").Find(&rows).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取令牌失败")
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, r := range rows {
		items = append(items, apiTokenPayload(r))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// APITokenCreate 生成一个新令牌。返回体里的 token 只出现这一次。
func (a *API) APITokenCreate(c *gin.Context) {
	me := currentUser(c)
	var in struct {
		Label     string  `json:"label"`
		ExpiresIn float64 `json:"expiresInDays"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	label := clipText(trim(in.Label), apiTokenLabelMax)
	if label == "" {
		label = "API 令牌"
	}
	days := apiTokenDefaultDays
	if in.ExpiresIn > 0 {
		days = int(in.ExpiresIn)
	}
	if days > apiTokenMaxDays {
		days = apiTokenMaxDays
	}

	token, err := a.issueSessionToken(c, me, time.Duration(days)*24*time.Hour, sessionKindAPI, label)
	if err != nil {
		fail(c, http.StatusInternalServerError, "生成令牌失败")
		return
	}
	// 回显刚建的那条记录（明文 token 只在上面的 token 返回）。
	var session models.UserSession
	a.DB.Where("user_id = ? AND kind = ?", me.ID, sessionKindAPI).Order("id DESC").First(&session)
	a.logAction(c, "创建 API 令牌", "token", session.ID, label)
	c.JSON(http.StatusCreated, gin.H{"token": token, "record": apiTokenPayload(session)})
}

// APITokenRevoke 吊销一个 API 令牌（只能吊销自己的）。
func (a *API) APITokenRevoke(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	me := currentUser(c)
	var row models.UserSession
	if err := a.DB.First(&row, id).Error; err != nil {
		fail(c, http.StatusNotFound, "令牌不存在")
		return
	}
	if row.UserID != me.ID || row.Kind != sessionKindAPI {
		fail(c, http.StatusForbidden, "没有权限")
		return
	}
	now := time.Now()
	if err := a.DB.Model(&row).Update("revoked_at", &now).Error; err != nil {
		fail(c, http.StatusInternalServerError, "吊销失败")
		return
	}
	a.logAction(c, "吊销 API 令牌", "token", row.ID, row.Label)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
