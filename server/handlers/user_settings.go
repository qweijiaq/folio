package handlers

import (
	"errors"
	"log"
	"net/http"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func defaultUserSetting(userID uint) models.UserSetting {
	return models.UserSetting{
		UserID:             userID,
		OpenFollow:         true,
		OpenFans:           true,
		OpenPrivateChat:    true,
		OpenCommentMessage: true,
		OpenDiggMessage:    true,
		OpenFollowMessage:  true,
		OpenAccessMessage:  true,
		EmailNotify:        false,
		OpenCollect:        false,
		HomeStyle:          "cover",
	}
}

// userSetting 在没有记录时返回默认值，保证老用户与刚注册用户都有合理设置。
func (a *API) userSetting(userID uint) models.UserSetting {
	var setting models.UserSetting
	err := a.DB.Where("user_id = ?", userID).First(&setting).Error
	if err == nil {
		if setting.HomeStyle == "" {
			setting.HomeStyle = "cover"
		}
		return setting
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		// 查询出错（不是“还没有记录”）也要保证不 panic，记一行日志后回退默认值。
		log.Printf("读取用户设置失败 user=%d: %v", userID, err)
	}
	return defaultUserSetting(userID)
}

func publicUserSettings(setting models.UserSetting) gin.H {
	return gin.H{
		"openFollow":      setting.OpenFollow,
		"openFans":        setting.OpenFans,
		"openPrivateChat": setting.OpenPrivateChat,
		"openCollect":     setting.OpenCollect,
		"featuredDocID":   setting.FeaturedDocID,
		"homeStyle":       setting.HomeStyle,
	}
}

func (a *API) MeSettings(c *gin.Context) {
	me := currentUser(c)
	c.JSON(http.StatusOK, gin.H{"settings": a.userSetting(me.ID)})
}

// identitySettings 把身份四字段展开成公开 payload；email 等联系方式不在其中。
func identitySettings(setting models.UserSetting) gin.H {
	return gin.H{
		"title":     setting.Title,
		"company":   setting.Company,
		"location":  setting.Location,
		"githubURL": setting.GithubURL,
	}
}

func (a *API) MeSettingsUpdate(c *gin.Context) {
	me := currentUser(c)
	// 全部指针：资料页只保存身份四字段时不带隐私开关，隐私开关保存时也不带身份字段，
	// 两者共用一个接口就必须区分"没提交"与"提交了零值"，否则互相清空。
	var in struct {
		OpenFollow         *bool   `json:"openFollow"`
		OpenFans           *bool   `json:"openFans"`
		OpenPrivateChat    *bool   `json:"openPrivateChat"`
		OpenCommentMessage *bool   `json:"openCommentMessage"`
		OpenDiggMessage    *bool   `json:"openDiggMessage"`
		OpenFollowMessage  *bool   `json:"openFollowMessage"`
		OpenAccessMessage  *bool   `json:"openAccessMessage"`
		EmailNotify        *bool   `json:"emailNotify"`
		OpenCollect        *bool   `json:"openCollect"`
		HomeStyle          *string `json:"homeStyle"`
		Title              *string `json:"title"`
		Company            *string `json:"company"`
		Location           *string `json:"location"`
		GithubURL          *string `json:"githubURL"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	homeStyle := ""
	if in.HomeStyle != nil {
		homeStyle = trim(*in.HomeStyle)
		if homeStyle == "" {
			homeStyle = "cover"
		}
		if homeStyle != "cover" && homeStyle != "compact" && homeStyle != "plain" {
			bad(c, "主页样式不正确")
			return
		}
	}
	for _, field := range []struct {
		value  *string
		limit  int
		errMsg string
	}{
		{in.Title, 64, "一句话身份最多 64 个字符"},
		{in.Company, 64, "所在公司最多 64 个字符"},
		{in.Location, 64, "所在城市最多 64 个字符"},
	} {
		if field.value == nil {
			continue
		}
		*field.value = trim(*field.value)
		if !validIdentityText(*field.value, field.limit) {
			bad(c, field.errMsg)
			return
		}
	}
	if in.GithubURL != nil {
		*in.GithubURL = trim(*in.GithubURL)
		// 先判长度再清洗协议：超长链接要 400（MySQL 严格模式会 1406），
		// 不能因为协议不合格被清成空串就顺手放行。
		if !validIdentityText(*in.GithubURL, identityLinkLimit) {
			bad(c, "GitHub 链接最多 200 个字符")
			return
		}
		*in.GithubURL = cleanLink(*in.GithubURL)
	}

	setting := a.userSetting(me.ID)
	for _, toggle := range []struct {
		value *bool
		dest  *bool
	}{
		{in.OpenFollow, &setting.OpenFollow},
		{in.OpenFans, &setting.OpenFans},
		{in.OpenPrivateChat, &setting.OpenPrivateChat},
		{in.OpenCommentMessage, &setting.OpenCommentMessage},
		{in.OpenDiggMessage, &setting.OpenDiggMessage},
		{in.OpenCollect, &setting.OpenCollect},
	} {
		if toggle.value != nil {
			*toggle.dest = *toggle.value
		}
	}
	if in.OpenFollowMessage != nil {
		setting.OpenFollowMessage = *in.OpenFollowMessage
	}
	if in.OpenAccessMessage != nil {
		setting.OpenAccessMessage = *in.OpenAccessMessage
	}
	if in.EmailNotify != nil {
		setting.EmailNotify = *in.EmailNotify
	}
	if homeStyle != "" {
		setting.HomeStyle = homeStyle
	}
	if in.Title != nil {
		setting.Title = *in.Title
	}
	if in.Company != nil {
		setting.Company = *in.Company
	}
	if in.Location != nil {
		setting.Location = *in.Location
	}
	if in.GithubURL != nil {
		setting.GithubURL = *in.GithubURL
	}
	followMessage := setting.OpenFollowMessage
	accessMessage := setting.OpenAccessMessage
	emailNotify := setting.EmailNotify
	// 两次写入必须同事务：只成功一次会让隐私开关与通知开关处于互相矛盾的状态。
	if err := a.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&setting).Error; err != nil {
			return err
		}
		// 这三个字段带数据库默认值 true，GORM 创建时会把 false 当作零值省略并回填默认值，
		// 因此用保存前的目标值显式回写。
		return tx.Model(&setting).UpdateColumns(map[string]any{
			"open_follow_message": followMessage,
			"open_access_message": accessMessage,
			"email_notify":        emailNotify,
		}).Error
	}); err != nil {
		fail(c, http.StatusInternalServerError, "保存通知设置失败")
		return
	}
	setting.OpenFollowMessage = followMessage
	setting.OpenAccessMessage = accessMessage
	setting.EmailNotify = emailNotify
	c.JSON(http.StatusOK, gin.H{"settings": setting})
}

// SetFeaturedDoc 设置个人主页置顶文章；传 0 取消置顶。
func (a *API) SetFeaturedDoc(c *gin.Context) {
	me := currentUser(c)
	var in struct {
		DocID uint `json:"docID"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	setting := a.userSetting(me.ID)
	if in.DocID == 0 {
		setting.FeaturedDocID = nil
	} else {
		var doc models.Document
		if err := a.DB.Where("id = ? AND author_id = ? AND kind = ? AND status = ?",
			in.DocID, me.ID, models.KindArticle, models.StatusPublished).First(&doc).Error; err != nil {
			bad(c, "只能置顶自己已发布的文章")
			return
		}
		id := doc.ID
		setting.FeaturedDocID = &id
	}
	if err := a.DB.Save(&setting).Error; err != nil {
		fail(c, http.StatusInternalServerError, "设置置顶失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"settings": setting})
}
