package handlers

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 站点设置几乎每个请求都要读（注册开关、验证码、页脚/SEO 文案），
// 后台写入会显式失效，因此可以放心缓存稍久一点。
const siteSettingCacheTTL = 30 * time.Second

// siteSettingCache 缓存已落库的站点设置行。只缓存「库里真实存在」的行：
// 老库还没有记录时回退默认值，但默认值不缓存，避免 EnsureSiteSetting 建行后
// 仍读到缓存里的老默认值。返回的结构体是只读共享的，调用方不得改写其中的切片。
type siteSettingCache struct {
	mu      sync.Mutex
	setting models.SiteSetting
	at      time.Time
	valid   bool
	// now 仅供测试注入时钟，nil 时使用 time.Now。
	now func() time.Time
}

// clock 返回缓存过期判断所用的当前时间。
func (c *siteSettingCache) clock() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

// get 读取站点设置缓存。
func (c *siteSettingCache) get() (models.SiteSetting, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.valid {
		return models.SiteSetting{}, false
	}
	if c.clock().Sub(c.at) >= siteSettingCacheTTL {
		return models.SiteSetting{}, false
	}
	return c.setting, true
}

// put 写入站点设置缓存。
func (c *siteSettingCache) put(setting models.SiteSetting) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.setting = setting
	c.at = c.clock()
	c.valid = true
}

// invalidate 使站点设置缓存失效。
func (c *siteSettingCache) invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.valid = false
}

// defaultSiteSetting 是老库还没有设置行时使用的默认值。
func (a *API) defaultSiteSetting() models.SiteSetting {
	return models.SiteSetting{
		Base:          models.Base{ID: 1},
		SiteName:      a.Cfg.SiteName,
		SiteDesc:      a.Cfg.SiteDesc,
		SiteOwner:     a.Cfg.SiteOwner,
		AllowRegister: true,
		LoginCaptcha:  a.Cfg.LoginCaptcha,
	}
}

// readSiteSettingRow 直接从库里读设置行，并告诉调用方这一行是否真实存在。
// 只有“记录不存在”才回退默认值，其余读取错误原样返回。
func (a *API) readSiteSettingRow() (models.SiteSetting, bool, error) {
	var setting models.SiteSetting
	err := a.DB.First(&setting, 1).Error
	if err == nil && setting.ID != 0 {
		return setting, true, nil
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return models.SiteSetting{}, false, err
	}
	return a.defaultSiteSetting(), false, nil
}

// siteSettingRow 读取设置行用于回写：只有“记录不存在”才回退默认值，
// 其余读取错误原样返回，避免调用方拿零值结构体整行覆盖库里的开关。
// 回写基线始终直读数据库，不经过短 TTL 缓存。
func (a *API) siteSettingRow() (models.SiteSetting, error) {
	setting, _, err := a.readSiteSettingRow()
	return setting, err
}

// siteSetting 返回当前站点设置；老库还没有记录时回退到环境变量。
func (a *API) siteSetting() models.SiteSetting {
	if cached, ok := a.settings.get(); ok {
		return cached
	}
	setting, found, err := a.readSiteSettingRow()
	if err != nil {
		// 读不到设置不等于“没有设置”：这里是注册开关与图形验证码的唯一真相源，
		// 瞬时故障不能把已经关闭的公开注册重新放开（fail-closed）。
		log.Printf("读取站点设置失败: %v", err)
		fallback := a.defaultSiteSetting()
		fallback.AllowRegister = false
		return fallback
	}
	if found {
		a.settings.put(setting)
	}
	return setting
}

// settingText 返回去除空白的设置值，为空时使用回退值。
func settingText(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

// loginCaptchaEnabled 报告登录是否启用验证码。
func (a *API) loginCaptchaEnabled() bool {
	return a.siteSetting().LoginCaptcha
}

// qqLoginEnabled 同时要求环境变量凭据完整，并且后台开关没有关闭。
// 老库没有 qq_login 字段值时，沿用“配置了凭据就启用”的行为。
func (a *API) qqLoginEnabled() bool {
	if !a.Cfg.QQEnabled() {
		return false
	}
	setting := a.siteSetting()
	if setting.QQLogin == nil {
		return true
	}
	return *setting.QQLogin
}

// allowRegistration 报告是否开放注册。
func (a *API) allowRegistration() bool {
	return a.siteSetting().AllowRegister
}

// siteInfo 返回站点公开配置信息。
func (a *API) siteInfo() gin.H {
	setting := a.siteSetting()
	return gin.H{
		"name":        settingText(setting.SiteName, a.Cfg.SiteName),
		"description": settingText(setting.SiteDesc, a.Cfg.SiteDesc),
		"owner": gin.H{
			"name":   settingText(setting.SiteOwner, a.Cfg.SiteOwner),
			"github": settingText(setting.OwnerGithub, a.Cfg.SiteGithub),
		},
		"year":            time.Now().Year(),
		"allowRegister":   setting.AllowRegister,
		"maxAttachmentMB": a.Cfg.AttachmentLimitMB(),
		"icpBeian":        setting.ICPBeian,
		"policeBeian":     setting.PoliceBeian,
		// 仅演示模式携带：Mock 模式从命令到 health 通过的实测秒数，非 demo 恒为 0。
		"demoBootSeconds": a.demoBootSeconds(),
	}
}

// AdminSettings 返回后台站点设置。
func (a *API) AdminSettings(c *gin.Context) {
	setting, err := a.siteSettingRow()
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取站点设置失败")
		return
	}
	var articles []struct {
		ID    uint   `json:"value"`
		Title string `json:"label"`
	}
	if err := a.DB.Model(&models.Document{}).Select("id", "title").
		Where("kind = ? AND status = ?", models.KindArticle, models.StatusPublished).
		Order("pinned DESC, COALESCE(published_at, created_at) DESC, id DESC").Find(&articles).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取头条候选文章失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"leadArticles": articles,
		"settings":     setting,
		"qqConfigured": a.Cfg.QQEnabled(),
		"qqLogin":      a.qqLoginEnabled(),
	})
}

// AdminAccess 返回站点访问控制设置。
func (a *API) AdminAccess(c *gin.Context) {
	setting, err := a.siteSettingRow()
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取站点设置失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"allowRegister": setting.AllowRegister,
		"loginCaptcha":  setting.LoginCaptcha,
		"qqLogin":       a.Cfg.QQEnabled() && (setting.QQLogin == nil || *setting.QQLogin),
		"qqConfigured":  a.Cfg.QQEnabled(),
	})
}

// AdminAccessUpdate 更新站点访问控制设置。
func (a *API) AdminAccessUpdate(c *gin.Context) {
	var in struct {
		AllowRegister bool  `json:"allowRegister"`
		LoginCaptcha  *bool `json:"loginCaptcha"`
		QQLogin       bool  `json:"qqLogin"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	if in.QQLogin && !a.Cfg.QQEnabled() {
		bad(c, "请先在环境变量配置 QQ 互联凭据，再开启 QQ 登录")
		return
	}
	setting, err := a.siteSettingRow()
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取站点设置失败")
		return
	}
	setting.AllowRegister = in.AllowRegister
	if a.Cfg.QQEnabled() {
		setting.QQLogin = &in.QQLogin
	}
	if in.LoginCaptcha != nil {
		setting.LoginCaptcha = *in.LoginCaptcha
	}
	if err := a.DB.Save(&setting).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存注册设置失败")
		return
	}
	a.logAction(c, "更新注册设置", "site", setting.ID, "更新公开注册、QQ 登录与登录验证码")
	a.settings.invalidate()
	// allowRegister 也随站点信息进首页 payload，开关变更要让首页立刻跟上。
	a.home.invalidate()
	c.JSON(http.StatusOK, gin.H{
		"access": gin.H{
			"allowRegister": setting.AllowRegister,
			"loginCaptcha":  setting.LoginCaptcha,
			"qqLogin":       a.Cfg.QQEnabled() && (setting.QQLogin == nil || *setting.QQLogin),
			"qqConfigured":  a.Cfg.QQEnabled(),
		},
		"site": a.siteInfo(),
	})
}

// AdminSettingsUpdate 更新站点设置并清理缓存。
func (a *API) AdminSettingsUpdate(c *gin.Context) {
	var in struct {
		// 三个站点字段改为指针：前端按卡片分次保存，只提交本卡字段时，
		// nil 表示「这次不改」，不能被零值覆盖成空串（站点名清空会让前台标题消失）。
		HomeLeadID    *uint   `json:"homeLeadID"`
		SiteName      *string `json:"siteName"`
		SiteDesc      *string `json:"siteDesc"`
		SiteOwner     *string `json:"siteOwner"`
		AllowRegister *bool   `json:"allowRegister"`
		LoginCaptcha  *bool   `json:"loginCaptcha"`
		ICPBeian      *string `json:"icpBeian"`
		PoliceBeian   *string `json:"policeBeian"`
		OwnerGithub   *string `json:"ownerGithub"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	if in.SiteName != nil {
		*in.SiteName = trim(*in.SiteName)
		if runeLen(*in.SiteName) < 1 || runeLen(*in.SiteName) > 32 {
			bad(c, "站点名称需在 1-32 个字符之间")
			return
		}
	}
	if in.SiteDesc != nil {
		*in.SiteDesc = trim(*in.SiteDesc)
		if runeLen(*in.SiteDesc) > 120 {
			bad(c, "站点描述最多 120 个字符")
			return
		}
	}
	if in.SiteOwner != nil {
		*in.SiteOwner = trim(*in.SiteOwner)
		if runeLen(*in.SiteOwner) > 32 {
			bad(c, "维护者名称最多 32 个字符")
			return
		}
	}
	if in.ICPBeian != nil {
		*in.ICPBeian = trim(*in.ICPBeian)
		if runeLen(*in.ICPBeian) > 64 {
			bad(c, "ICP 备案号最多 64 个字符")
			return
		}
	}
	if in.PoliceBeian != nil {
		*in.PoliceBeian = trim(*in.PoliceBeian)
		if runeLen(*in.PoliceBeian) > 64 {
			bad(c, "公安备案号最多 64 个字符")
			return
		}
	}
	// 长度上限先于 cleanLink 判定：319 字符的合法 https 链接同样要拦成 400，
	// 而不是先被协议清洗成空串再"成功"保存。
	if in.OwnerGithub != nil {
		*in.OwnerGithub = trim(*in.OwnerGithub)
		if !validIdentityText(*in.OwnerGithub, identityLinkLimit) {
			bad(c, "GitHub 链接最多 200 个字符")
			return
		}
		*in.OwnerGithub = cleanLink(*in.OwnerGithub)
	}
	// 用库里的基线行回写，避免 First 失败时拿零值结构体把 qq_login 等本接口不管辖的列清空。
	setting, err := a.siteSettingRow()
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取站点设置失败")
		return
	}
	if in.HomeLeadID != nil && (setting.HomeLeadID == nil || *setting.HomeLeadID != *in.HomeLeadID) {
		if *in.HomeLeadID != 0 {
			var count int64
			if err := a.DB.Model(&models.Document{}).Where("id = ? AND kind = ? AND status = ?",
				*in.HomeLeadID, models.KindArticle, models.StatusPublished).Count(&count).Error; err != nil {
				fail(c, http.StatusInternalServerError, "读取头条文章失败")
				return
			}
			if count == 0 {
				bad(c, "首页头条只能选择已发布的文章")
				return
			}
		}
		setting.HomeLeadID = in.HomeLeadID
	}
	if in.SiteName != nil {
		setting.SiteName = *in.SiteName
	}
	if in.SiteDesc != nil {
		setting.SiteDesc = *in.SiteDesc
	}
	if in.SiteOwner != nil {
		setting.SiteOwner = *in.SiteOwner
	}
	if in.AllowRegister != nil {
		setting.AllowRegister = *in.AllowRegister
	}
	if in.LoginCaptcha != nil {
		setting.LoginCaptcha = *in.LoginCaptcha
	}
	if in.ICPBeian != nil {
		setting.ICPBeian = *in.ICPBeian
	}
	if in.PoliceBeian != nil {
		setting.PoliceBeian = *in.PoliceBeian
	}
	if in.OwnerGithub != nil {
		setting.OwnerGithub = *in.OwnerGithub
	}
	if err := a.DB.Save(&setting).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存站点设置失败")
		return
	}
	a.logAction(c, "更新设置", "site", setting.ID, "更新站点名称、维护者、GitHub与注册开关")
	a.settings.invalidate()
	// 站点设置会出现在首页 payload 的 site 里：管理员改名/关注册后期望立刻看到，
	// 不能等 10 秒 TTL 自然过期。内容写入不失效（个人站可接受 10 秒内的陈旧）。
	a.home.invalidate()
	a.frontpage.invalidate()
	c.JSON(http.StatusOK, gin.H{"settings": setting, "site": a.siteInfo()})
}
