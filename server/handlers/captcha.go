package handlers

import (
	"image/color"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/mojocn/base64Captcha"
)

// isLoopback 判断客户端地址是否来自本机回环网段。
func isLoopback(ip string) bool {
	parsed := net.ParseIP(strings.TrimSpace(ip))
	return parsed != nil && parsed.IsLoopback()
}

// CaptchaImage 生成一张 4 位图形验证码。关闭时返回 enabled=false，前端据此隐藏输入框。
func (a *API) CaptchaImage(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !a.loginCaptchaEnabled() {
		c.JSON(http.StatusOK, gin.H{"enabled": false})
		return
	}
	// 制图与 PNG 编码都是 CPU 密集操作，且会占用共享的验证码存储，与登录/注册保持同样的 IP 限流。
	if ok, retry := a.Limiter.Allow(ipRateKey("captcha", c.ClientIP()), 30, time.Minute); !ok {
		tooMany(c, retry)
		return
	}
	driver := base64Captcha.NewDriverString(
		44,
		132,
		2,
		base64Captcha.OptionShowSlimeLine,
		4,
		"23456789abcdefghjkmnpqrstuvwxyz",
		&color.RGBA{R: 246, G: 243, B: 234, A: 255},
		nil,
		nil,
	)
	captcha := base64Captcha.NewCaptcha(driver, a.Captcha)
	id, image, answer, err := captcha.Generate()
	if err != nil {
		fail(c, http.StatusInternalServerError, "生成图形验证码失败")
		return
	}
	payload := gin.H{
		"enabled":   true,
		"captchaId": id,
		"image":     image,
	}
	if a.Cfg.CaptchaDebug && isLoopback(c.ClientIP()) {
		// 仅回环地址（本机开发/自测）返回答案，避免生产误配后验证码被直接绕过。
		payload["debugCode"] = answer
	}
	c.JSON(http.StatusOK, payload)
}

// requireCaptcha 在开启图形验证码时校验并消费一次验证码。
func (a *API) requireCaptcha(c *gin.Context, id, code string) bool {
	if !a.loginCaptchaEnabled() {
		return true
	}
	id = strings.TrimSpace(id)
	code = strings.TrimSpace(code)
	if id == "" || code == "" {
		bad(c, "请先完成图形验证码")
		return false
	}
	if a.Captcha == nil || !a.Captcha.Verify(id, code, true) {
		bad(c, "图形验证码错误，请重试")
		return false
	}
	return true
}
