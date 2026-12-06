package handlers

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"folio/server/config"

	"github.com/gin-gonic/gin"
)

// SecurityHeaders 给所有响应补上基础安全头。
//
// 这里是全站安全头的唯一来源：部署层的 Caddyfile 刻意不再设置 HSTS、
// X-Content-Type-Options、Referrer-Policy、Permissions-Policy（见 deploy/Caddyfile
// 顶部注释）。两边都写会出现重复响应头，浏览器对重复安全头的取舍不一致；
// 统一由 Go 输出也保证本地 go run 与容器内行为一致。
//
// CSP 允许站点自己的脚本、内联样式（Vue 会写 style 属性）、站内 WebSocket，
// 以及 Markdown 里的 https 图片。
func SecurityHeaders(cfg config.Config) gin.HandlerFunc {
	const csp = "default-src 'self'; img-src 'self' data: https:; media-src 'self' https:; " +
		"style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self' ws: wss:; " +
		"font-src 'self' data:; frame-ancestors 'self'; base-uri 'self'; form-action 'self'; object-src 'none'"
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "SAMEORIGIN")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("X-Permitted-Cross-Domain-Policies", "none")
		h.Set("Content-Security-Policy", csp)
		if c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https") {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		c.Next()
	}
}

// BodyLimit 限制请求体大小：普通 JSON 2MB，图片/附件上传为配置上限再加 1MB 的 multipart 余量。
// mediaMB 是媒体上传（/api/media）的放行上限，取图片/视频/音频三个配置里的最大值：
// 否则视频会被按图片上限截断，handler 里基于 MaxVideoMB 的校验永远触发不到。
func BodyLimit(maxUploadMB, mediaMB int) gin.HandlerFunc {
	if maxUploadMB < 1 {
		maxUploadMB = 10
	}
	if mediaMB < maxUploadMB {
		mediaMB = maxUploadMB
	}
	jsonLimit := int64(2 << 20)
	uploadLimit := int64(maxUploadMB)*(1<<20) + (1 << 20)
	mediaLimit := int64(mediaMB)*(1<<20) + (1 << 20)
	return func(c *gin.Context) {
		limit := jsonLimit
		// 图片与附件都是 multipart 大文件上传，否则附件会被 2MB 硬截断，
		// handler 里基于 MaxUploadMB 的校验永远触发不到。
		if p := c.Request.URL.Path; strings.HasPrefix(p, "/api/images") || strings.HasPrefix(p, "/api/attachments") {
			limit = uploadLimit
		} else if strings.HasPrefix(c.Request.URL.Path, "/api/media") {
			limit = mediaLimit
		}
		if c.Request.ContentLength > limit {
			fail(c, http.StatusRequestEntityTooLarge, fmt.Sprintf("请求体不能超过 %dMB", limit>>20))
			return
		}
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		}
		c.Next()
	}
}

// originAllowed 只放行站点自身、WebURL 和本地开发地址，避免反射任意 Origin。
func originAllowed(cfg config.Config, origin string) bool {
	origin = strings.TrimSpace(origin)
	if origin == "" {
		return false
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" {
		return false
	}
	normalized := strings.ToLower(parsed.Scheme + "://" + parsed.Host)
	for _, raw := range []string{cfg.SiteURL, cfg.WebURL} {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		target, err := url.Parse(raw)
		if err != nil || target.Host == "" {
			continue
		}
		if strings.ToLower(target.Scheme+"://"+target.Host) == normalized {
			return true
		}
	}
	switch strings.ToLower(parsed.Hostname()) {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}
