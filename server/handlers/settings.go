package handlers

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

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

// siteSettingRow 读取设置行用于回写：只有“记录不存在”才回退默认值，
// 其余读取错误原样返回，避免调用方拿零值结构体整行覆盖库里的开关。
func (a *API) siteSettingRow() (models.SiteSetting, error) {
	var setting models.SiteSetting
	err := a.DB.First(&setting, 1).Error
	if err == nil && setting.ID != 0 {
		return setting, nil
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return models.SiteSetting{}, err
	}
	return a.defaultSiteSetting(), nil
}

// siteSetting 返回当前站点设置；老库还没有记录时回退到环境变量。
func (a *API) siteSetting() models.SiteSetting {
	setting, err := a.siteSettingRow()
	if err != nil {
		// 读不到设置不等于“没有设置”：这里是注册开关与图形验证码的唯一真相源，
		// 瞬时故障不能把已经关闭的公开注册重新放开（fail-closed）。
		log.Printf("读取站点设置失败: %v", err)
		fallback := a.defaultSiteSetting()
		fallback.AllowRegister = false
		return fallback
	}
	return setting
}

func settingText(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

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

func (a *API) allowRegistration() bool {
	return a.siteSetting().AllowRegister
}

func (a *API) siteInfo() gin.H {
	setting := a.siteSetting()
	return gin.H{
		"name":        settingText(setting.SiteName, a.Cfg.SiteName),
		"description": settingText(setting.SiteDesc, a.Cfg.SiteDesc),
		// owner 是站主身份对象（不再是一个名字字符串）：首页身份行与关于页
		// 都需要 bio/社交链接，name 仍保留供页脚等旧位置使用。
		"owner": gin.H{
			"name":    settingText(setting.SiteOwner, a.Cfg.SiteOwner),
			"bio":     setting.OwnerBio,
			"github":  settingText(setting.OwnerGithub, a.Cfg.SiteGithub),
			"email":   setting.OwnerEmail,
			"twitter": setting.OwnerTwitter,
			"since":   setting.OwnerSince,
		},
		// about 是「关于我」强化区：渲染端按 section 判空逐段跳过，
		// 所以切片必须输出 [] 而不是 null——null 在 Vue 里不能直接 .length。
		"about": gin.H{
			"intro":      setting.OwnerIntro,
			"status":     setting.OwnerStatus,
			"qa":         aboutQAOut(setting.AboutQA),
			"milestones": aboutMilestonesOut(setting.AboutMilestones),
			"now": gin.H{
				"items":   aboutNowOut(setting.AboutNow),
				"updated": setting.NowUpdated,
			},
		},
		"year":          time.Now().Year(),
		"allowRegister": setting.AllowRegister,
		"icpBeian":      setting.ICPBeian,
		"policeBeian":   setting.PoliceBeian,
		// 仅演示模式携带：Mock 模式从命令到 health 通过的实测秒数，非 demo 恒为 0。
		"demoBootSeconds": a.demoBootSeconds(),
	}
}

// aboutQAOut 保证未填写时输出空数组：历史库里的 NULL 列与 nil 切片都归一成 []。
func aboutQAOut(items []models.AboutQAItem) []models.AboutQAItem {
	if items == nil {
		return []models.AboutQAItem{}
	}
	return items
}

func aboutMilestonesOut(items []models.AboutMilestone) []models.AboutMilestone {
	if items == nil {
		return []models.AboutMilestone{}
	}
	return items
}

func aboutNowOut(items []string) []string {
	if items == nil {
		return []string{}
	}
	return items
}

func (a *API) AdminSettings(c *gin.Context) {
	setting := a.siteSetting()
	c.JSON(http.StatusOK, gin.H{
		// 管理端回显同样把切片归一成 []：后台表单直接绑定列表，null 会让循环报错。
		"settings":     withAboutArrays(setting),
		"qqConfigured": a.Cfg.QQEnabled(),
		"qqLogin":      a.qqLoginEnabled(),
	})
}

// withAboutArrays 让管理端回显的三个切片也输出 []，前端表单不必区分 null 与空。
func withAboutArrays(setting models.SiteSetting) models.SiteSetting {
	setting.AboutQA = aboutQAOut(setting.AboutQA)
	setting.AboutMilestones = aboutMilestonesOut(setting.AboutMilestones)
	setting.AboutNow = aboutNowOut(setting.AboutNow)
	return setting
}

func (a *API) AdminAccess(c *gin.Context) {
	setting := a.siteSetting()
	c.JSON(http.StatusOK, gin.H{
		"allowRegister": setting.AllowRegister,
		"qqLogin":       a.qqLoginEnabled(),
		"qqConfigured":  a.Cfg.QQEnabled(),
	})
}

func (a *API) AdminAccessUpdate(c *gin.Context) {
	var in struct {
		AllowRegister bool `json:"allowRegister"`
		QQLogin       bool `json:"qqLogin"`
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
	setting.QQLogin = &in.QQLogin
	if err := a.DB.Save(&setting).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存注册设置失败")
		return
	}
	a.logAction(c, "更新注册设置", "site", setting.ID, "更新公开注册与 QQ 登录开关")
	// allowRegister 也随站点信息进首页 payload，开关变更要让首页立刻跟上。
	a.home.invalidate()
	c.JSON(http.StatusOK, gin.H{
		"access": gin.H{
			"allowRegister": setting.AllowRegister,
			"qqLogin":       a.qqLoginEnabled(),
			"qqConfigured":  a.Cfg.QQEnabled(),
		},
		"site": a.siteInfo(),
	})
}

func (a *API) AdminSettingsUpdate(c *gin.Context) {
	var in struct {
		// 三个站点字段改为指针：前端按卡片分次保存，只提交本卡字段时，
		// nil 表示「这次不改」，不能被零值覆盖成空串（站点名清空会让前台标题消失）。
		SiteName        *string                  `json:"siteName"`
		SiteDesc        *string                  `json:"siteDesc"`
		SiteOwner       *string                  `json:"siteOwner"`
		AllowRegister   *bool                    `json:"allowRegister"`
		LoginCaptcha    *bool                    `json:"loginCaptcha"`
		ICPBeian        *string                  `json:"icpBeian"`
		PoliceBeian     *string                  `json:"policeBeian"`
		OwnerBio        *string                  `json:"ownerBio"`
		OwnerGithub     *string                  `json:"ownerGithub"`
		OwnerEmail      *string                  `json:"ownerEmail"`
		OwnerTwitter    *string                  `json:"ownerTwitter"`
		OwnerSince      *int                     `json:"ownerSince"`
		OwnerIntro      *string                  `json:"ownerIntro"`
		OwnerStatus     *string                  `json:"ownerStatus"`
		AboutQA         *[]models.AboutQAItem    `json:"aboutQA"`
		AboutMilestones *[]models.AboutMilestone `json:"aboutMilestones"`
		AboutNow        *[]string                `json:"aboutNow"`
		NowUpdated      *string                  `json:"nowUpdated"`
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
	// 指针字段：nil 表示本接口不关心（旧客户端只提交原有字段），
	// 与 siteName 那种"整表单必填"的语义区分开，避免保存站点名时清空身份。
	if in.OwnerBio != nil {
		*in.OwnerBio = trim(*in.OwnerBio)
		if !validIdentityText(*in.OwnerBio, 500) {
			bad(c, "关于我最多 500 个字符")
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
	if in.OwnerTwitter != nil {
		*in.OwnerTwitter = trim(*in.OwnerTwitter)
		if !validIdentityText(*in.OwnerTwitter, identityLinkLimit) {
			bad(c, "X / Twitter 链接最多 200 个字符")
			return
		}
		*in.OwnerTwitter = cleanLink(*in.OwnerTwitter)
	}
	if in.OwnerEmail != nil {
		*in.OwnerEmail = trim(*in.OwnerEmail)
		if !validIdentityText(*in.OwnerEmail, identityEmailLimit) {
			bad(c, "邮箱最多 128 个字符")
			return
		}
		if !validEmail(*in.OwnerEmail) {
			bad(c, "联系邮箱格式不正确")
			return
		}
	}
	if in.OwnerSince != nil && !validOwnerSince(*in.OwnerSince) {
		bad(c, "开始写作年份不正确")
		return
	}
	// 关于我强化字段：文本超限 400，切片超条数/超长也 400；链接与日期是"清洗"
	// 而非拒绝（作者多半只是手误，整表单不该为它失败）。
	if in.OwnerIntro != nil {
		*in.OwnerIntro = trim(*in.OwnerIntro)
		if !validIdentityText(*in.OwnerIntro, aboutIntroLimit) {
			bad(c, "关于我长介绍最多 3000 个字符")
			return
		}
	}
	if in.OwnerStatus != nil {
		*in.OwnerStatus = trim(*in.OwnerStatus)
		if !validIdentityText(*in.OwnerStatus, aboutStatusLimit) {
			bad(c, "状态行最多 200 个字符")
			return
		}
	}
	var qa []models.AboutQAItem
	if in.AboutQA != nil {
		cleaned, msg := cleanAboutQA(*in.AboutQA)
		if msg != "" {
			bad(c, msg)
			return
		}
		qa = cleaned
	}
	var milestones []models.AboutMilestone
	if in.AboutMilestones != nil {
		cleaned, msg := cleanAboutMilestones(*in.AboutMilestones)
		if msg != "" {
			bad(c, msg)
			return
		}
		milestones = cleaned
	}
	var nowItems []string
	if in.AboutNow != nil {
		cleaned, msg := cleanAboutNow(*in.AboutNow)
		if msg != "" {
			bad(c, msg)
			return
		}
		nowItems = cleaned
	}

	// 用库里的基线行回写，避免 First 失败时拿零值结构体把 qq_login 等本接口不管辖的列清空。
	setting, err := a.siteSettingRow()
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取站点设置失败")
		return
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
	if in.OwnerBio != nil {
		setting.OwnerBio = *in.OwnerBio
	}
	if in.OwnerGithub != nil {
		setting.OwnerGithub = *in.OwnerGithub
	}
	if in.OwnerEmail != nil {
		setting.OwnerEmail = *in.OwnerEmail
	}
	if in.OwnerTwitter != nil {
		setting.OwnerTwitter = *in.OwnerTwitter
	}
	if in.OwnerSince != nil {
		setting.OwnerSince = *in.OwnerSince
	}
	if in.OwnerIntro != nil {
		setting.OwnerIntro = *in.OwnerIntro
	}
	if in.OwnerStatus != nil {
		setting.OwnerStatus = *in.OwnerStatus
	}
	// 切片用 nil 区分"本接口不关心"与"清空"：前端删掉最后一行时会提交 []，
	// 保存成空切片而不是保留旧值。
	if in.AboutQA != nil {
		setting.AboutQA = qa
	}
	if in.AboutMilestones != nil {
		setting.AboutMilestones = milestones
	}
	if in.AboutNow != nil {
		setting.AboutNow = nowItems
	}
	if in.NowUpdated != nil {
		setting.NowUpdated = cleanAboutDate(*in.NowUpdated)
	}
	if err := a.DB.Save(&setting).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存站点设置失败")
		return
	}
	a.logAction(c, "更新设置", "site", setting.ID, "更新站点名称、站主身份、关于我与注册开关")
	// 站点设置会出现在首页 payload 的 site 里：管理员改名/关注册后期望立刻看到，
	// 不能等 10 秒 TTL 自然过期。内容写入不失效（个人站可接受 10 秒内的陈旧）。
	a.home.invalidate()
	c.JSON(http.StatusOK, gin.H{"settings": withAboutArrays(setting), "site": a.siteInfo()})
}
