package handlers

import (
	"errors"
	"net/http"
	"strings"

	"folio/server/models"
	"folio/server/secure"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// storedAIKey 读取用户为指定服务商保存的密钥。
func (a *API) storedAIKey(userID uint, provider string) (string, bool, error) {
	var row models.AIProviderKey
	if err := a.DB.Where("user_id = ? AND provider = ?", userID, provider).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", false, nil
		}
		return "", false, err
	}
	key, err := secure.Decrypt(a.Cfg.Secret, row.Key)
	if err != nil {
		return "", false, err
	}
	return key, true, nil
}

// AIKeys 返回当前用户已配置密钥的服务商列表。
func (a *API) AIKeys(c *gin.Context) {
	user := currentUser(c)
	var rows []models.AIProviderKey
	if err := a.DB.Select("provider").Where("user_id = ?", user.ID).Find(&rows).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取 API Key 列表失败")
		return
	}
	saved := make(map[string]bool, len(rows))
	for _, row := range rows {
		saved[row.Provider] = true
	}
	c.JSON(http.StatusOK, gin.H{"saved": saved})
}

// AISaveKey 保存或更新用户的 AI 服务密钥。
func (a *API) AISaveKey(c *gin.Context) {
	var in struct {
		Provider string `json:"provider"`
		APIKey   string `json:"apiKey"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	in.Provider = strings.ToLower(strings.TrimSpace(in.Provider))
	in.APIKey = strings.TrimSpace(in.APIKey)
	// 空 provider 在 aiProviderByID 内部会兜底成 anthropic，但落库用的仍是原值，
	// 结果会“保存成功”却永远匹配不上，所以这里要求显式选择并把 ID 归一化。
	if in.Provider == "" {
		bad(c, "请选择服务商")
		return
	}
	def, ok := a.aiProviderByID(in.Provider)
	if !ok {
		bad(c, "不支持这个服务商")
		return
	}
	in.Provider = def.ID
	if len(in.APIKey) < 10 || len(in.APIKey) > 512 {
		// 本地推理服务不需要 Key；空 Key 也允许「保存」（清除不等于不可用）。
		if !def.Local || strings.TrimSpace(in.APIKey) != "" {
			bad(c, "API Key 长度不正确")
			return
		}
	}
	sealed, err := secure.Encrypt(a.Cfg.Secret, in.APIKey)
	if err != nil {
		fail(c, http.StatusInternalServerError, "加密 API Key 失败")
		return
	}
	user := currentUser(c)
	var row models.AIProviderKey
	err = a.DB.Where("user_id = ? AND provider = ?", user.ID, in.Provider).First(&row).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		fail(c, http.StatusInternalServerError, "读取 API Key 失败")
		return
	}
	if row.ID == 0 {
		row = models.AIProviderKey{UserID: user.ID, Provider: in.Provider, Key: sealed}
	} else {
		row.Key = sealed
	}
	if err := a.DB.Save(&row).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存 API Key 失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"provider": in.Provider, "saved": true})
}

// AIDeleteKey 删除用户的 AI 服务密钥。
func (a *API) AIDeleteKey(c *gin.Context) {
	provider := strings.ToLower(strings.TrimSpace(c.Param("provider")))
	// 空 provider 会被 aiProviderByID 兜底成 anthropic，但删除条件用的仍是空串，
	// 结果既删不掉用户想删的 Key，还可能误删历史脏数据。
	if provider == "" {
		bad(c, "不支持这个服务商")
		return
	}
	if _, ok := a.aiProviderByID(provider); !ok {
		bad(c, "不支持这个服务商")
		return
	}
	user := currentUser(c)
	if err := a.DB.Where("user_id = ? AND provider = ?", user.ID, provider).Delete(&models.AIProviderKey{}).Error; err != nil {
		fail(c, http.StatusInternalServerError, "删除 API Key 失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"provider": provider, "saved": false})
}
