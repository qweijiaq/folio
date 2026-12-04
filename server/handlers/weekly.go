package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func weeklyToken() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (a *API) weeklyEnabled() bool {
	return a.Mail != nil && a.Mail.Enabled()
}

func (a *API) weeklyBaseURL() string {
	if base := strings.TrimRight(strings.TrimSpace(a.Cfg.SiteURL), "/"); base != "" {
		return base
	}
	if base := strings.TrimRight(strings.TrimSpace(a.Cfg.WebURL), "/"); base != "" {
		return base
	}
	return ""
}

// WeeklySubscribe 订阅周报：写未确认记录并发确认信。重复订阅返回同样成功文案，不泄露邮箱是否存在。
func (a *API) WeeklySubscribe(c *gin.Context) {
	var in struct {
		Email string `json:"email"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式有误")
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if _, err := mail.ParseAddress(email); err != nil || len(email) > 128 {
		bad(c, "邮箱格式不正确")
		return
	}
	if !a.weeklyEnabled() {
		fail(c, http.StatusServiceUnavailable, "本站未开启邮件周报")
		return
	}

	token, err := weeklyToken()
	if err != nil {
		fail(c, http.StatusInternalServerError, "订阅暂时不可用")
		return
	}
	var existing models.WeeklySubscription
	found := a.DB.Where("email = ?", email).First(&existing).Error == nil
	if found {
		// 已存在：退订过的重新拉起；未确认的重发确认信。响应文案保持一致。
		a.DB.Model(&existing).Updates(map[string]any{"token": token, "confirmed": false, "unsubscribed_at": nil})
	} else {
		if err := a.DB.Create(&models.WeeklySubscription{Email: email, Token: token}).Error; err != nil {
			fail(c, http.StatusInternalServerError, "订阅暂时不可用")
			return
		}
	}

	base := a.weeklyBaseURL()
	confirmLink := "/weekly?token=" + token
	if base != "" {
		confirmLink = base + confirmLink
	}
	body := "确认订阅 " + a.Cfg.SiteName + " 每周精选\n\n请打开下面的链接完成确认：\n" + confirmLink + "\n\n如果这不是你本人操作，忽略本邮件即可。"
	// 发送失败只记日志：不把「这个邮箱是否已订阅」暴露给调用方。
	if err := a.Mail.Send(c.Request.Context(), email, "确认订阅 "+a.Cfg.SiteName+" 周报", body); err != nil {
		log.Printf("发送周报确认信失败: %v", err)
	}
	// 统一成功文案，不因邮箱是否存在而不同。
	c.JSON(http.StatusOK, gin.H{"ok": true, "message": "如果这个邮箱有效，确认信已发出。"})
}

// WeeklyConfirm 确认订阅，跳转到前端结果页。
func (a *API) WeeklyConfirm(c *gin.Context) {
	token := strings.TrimSpace(c.Query("token"))
	if token == "" {
		c.Redirect(http.StatusFound, "/weekly?status=invalid")
		return
	}
	var sub models.WeeklySubscription
	if err := a.DB.Where("token = ?", token).First(&sub).Error; err != nil {
		c.Redirect(http.StatusFound, "/weekly?status=invalid")
		return
	}
	if sub.UnsubscribedAt == nil {
		a.DB.Model(&sub).Update("confirmed", true)
	}
	c.Redirect(http.StatusFound, "/weekly?status=confirmed")
}

// WeeklyUnsubscribe 退订（按 token）。
func (a *API) WeeklyUnsubscribe(c *gin.Context) {
	var in struct {
		Token string `json:"token"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式有误")
		return
	}
	token := strings.TrimSpace(in.Token)
	if token == "" {
		bad(c, "缺少退订令牌")
		return
	}
	now := time.Now()
	a.DB.Model(&models.WeeklySubscription{}).Where("token = ?", token).
		Updates(map[string]any{"confirmed": false, "unsubscribed_at": &now})
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// weeklyPickArticles 选取最近 7 天已发布、按浏览量排序的前 limit 篇（公开文章）。
func weeklyPickArticles(db *gorm.DB, now time.Time, limit int) ([]models.Document, error) {
	var docs []models.Document
	since := now.AddDate(0, 0, -7)
	if err := db.Where("status = ? AND kind = ? AND COALESCE(published_at, created_at) >= ?",
		models.StatusPublished, models.KindArticle, since).
		Order("view_count DESC, id DESC").Limit(limit).Find(&docs).Error; err != nil {
		return nil, err
	}
	return docs, nil
}

// WeeklyPickForTest 暴露给测试：选取周报候选文章。
func WeeklyPickForTest(db *gorm.DB, now time.Time, limit int) ([]models.Document, error) {
	return weeklyPickArticles(db, now, limit)
}

// SendWeeklyDigest 向所有已确认且未退订的订阅者发送本周精选。失败只记日志。
func (a *API) SendWeeklyDigest(now time.Time) {
	if !a.weeklyEnabled() {
		return
	}
	docs, err := weeklyPickArticles(a.DB, now, 5)
	if err != nil || len(docs) == 0 {
		if err != nil {
			log.Printf("周报精选读取失败: %v", err)
		}
		return
	}
	var subs []models.WeeklySubscription
	a.DB.Where("confirmed = ? AND unsubscribed_at IS NULL", true).Find(&subs)
	if len(subs) == 0 {
		return
	}
	base := a.weeklyBaseURL()
	var b strings.Builder
	b.WriteString(a.Cfg.SiteName + " · 本周精选\n\n")
	for _, doc := range docs {
		link := "/articles/" + strconv.FormatUint(uint64(doc.ID), 10)
		if base != "" {
			link = base + link
		}
		b.WriteString("· " + doc.Title + "\n  " + link + "\n")
		if doc.Abstract != "" {
			b.WriteString("  " + doc.Abstract + "\n")
		}
		b.WriteString("\n")
	}
	b.WriteString("——\n不想再收到？在任意一封周报底部点击退订即可。\n")
	for _, sub := range subs {
		body := b.String() + "\n退订：" + base + "/weekly?token=" + sub.Token + "&action=unsubscribe\n"
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		if err := a.Mail.Send(ctx, sub.Email, a.Cfg.SiteName+" 本周精选", body); err != nil {
			log.Printf("发送周报失败 %s: %v", sub.Email, err)
		}
		cancel()
	}
}
