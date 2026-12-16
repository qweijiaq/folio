package handlers

import (
	"errors"
	"log"
	"net/http"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// defaultUserSetting 返回新用户的默认偏好设置。
func defaultUserSetting(userID uint) models.UserSetting {
	return models.UserSetting{
		UserID:             userID,
		OpenPrivateChat:    true,
		OpenCommentMessage: true,
		OpenDiggMessage:    true,
		OpenAccessMessage:  true,
	}
}

// userSetting 在没有记录时返回默认值，保证老用户与刚注册用户都有合理设置。
func (a *API) userSetting(userID uint) models.UserSetting {
	var setting models.UserSetting
	err := a.DB.Where("user_id = ?", userID).First(&setting).Error
	if err == nil {
		return setting
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		// 查询出错（不是“还没有记录”）也要保证不 panic，记一行日志后回退默认值。
		log.Printf("读取用户设置失败 user=%d: %v", userID, err)
	}
	return defaultUserSetting(userID)
}

// publicUserSettings 返回可公开的用户偏好字段。
func publicUserSettings(setting models.UserSetting) gin.H {
	return gin.H{
		"openPrivateChat": setting.OpenPrivateChat,
	}
}

func (a *API) loadSettings(c *gin.Context, id uint) (models.UserSetting, bool) {
	var setting models.UserSetting
	err := a.DB.Where("user_id = ?", id).First(&setting).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return defaultUserSetting(id), true
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取用户设置失败")
		return setting, false
	}
	return setting, true
}

func (a *API) MeSettings(c *gin.Context) {
	me := currentUser(c)
	if setting, ok := a.loadSettings(c, me.ID); ok {
		c.JSON(http.StatusOK, gin.H{"settings": setting})
	}
}

// MeSettingsUpdate 更新当前用户的偏好设置。
func (a *API) MeSettingsUpdate(c *gin.Context) {
	me := currentUser(c)
	var in struct {
		OpenPrivateChat    *bool `json:"openPrivateChat"`
		OpenCommentMessage *bool `json:"openCommentMessage"`
		OpenDiggMessage    *bool `json:"openDiggMessage"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	setting, ok := a.loadSettings(c, me.ID)
	if !ok {
		return
	}
	for _, toggle := range []struct {
		value *bool
		dest  *bool
	}{
		{in.OpenPrivateChat, &setting.OpenPrivateChat},
		{in.OpenCommentMessage, &setting.OpenCommentMessage},
		{in.OpenDiggMessage, &setting.OpenDiggMessage},
	} {
		if toggle.value != nil {
			*toggle.dest = *toggle.value
		}
	}
	if err := a.DB.Omit("EmailNotify", "Title", "Company", "Location", "GithubURL", "FeaturedDocID").Save(&setting).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存通知设置失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"settings": setting})
}
