package handlers

import (
	"crypto/sha1"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// ServeIndex 提供前端入口 HTML 并注入页面元数据。
func (a *API) ServeIndex(c *gin.Context, dist string) {
	path := c.Request.URL.Path
	if path == "/projects" || path == "/projects/" {
		c.Redirect(http.StatusFound, "/#projects")
		return
	}
	if strings.HasPrefix(path, "/faq/") {
		if id, err := strconv.ParseUint(strings.TrimPrefix(path, "/faq/"), 10, 64); err == nil && id > 0 {
			c.Redirect(http.StatusFound, "/docs/"+strconv.FormatUint(id, 10))
			return
		}
	}
	if path == "/faq" || path == "/faq/" {
		c.Redirect(http.StatusFound, "/docs")
		return
	}
	// 兼容旧书签，不转发原查询参数或把策展 ID 当作作者合集 ID。
	legacy := strings.TrimSuffix(path, "/")
	switch {
	case legacy == "/collections" || strings.HasPrefix(legacy, "/collections/"):
		c.Redirect(http.StatusFound, "/series")
		return
	case legacy == "/reports" || legacy == "/reading":
		c.Redirect(http.StatusFound, "/articles")
		return
	case legacy == "/media" || strings.HasPrefix(legacy, "/media/"), legacy == "/links", legacy == "/trajectory", legacy == "/watch", legacy == "/changelog", legacy == "/shouts", legacy == "/questions":
		c.Redirect(http.StatusFound, "/")
		return
	}
	// 地址段与内容 kind 不符时先 302 到规范地址，别把同一篇内容发两份 HTML。
	if a.redirectKindMismatch(c, path) {
		return
	}
	raw, err := os.ReadFile(filepath.Join(dist, "index.html"))
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	meta := a.pageMetaFor(c, path)
	name, _ := a.siteMeta()
	title := meta.Title
	if title == "" {
		title = name
	} else if title != name {
		title = title + " · " + name
	}
	if path == "/" {
		title = "FOLIO"
	}
	page := injectPageMeta(string(raw), meta.tagsHTML(name), title)
	// 首屏快照参与 ETag，读取失败不能伪装成空首页。
	if path == "/" {
		page, err = a.injectHomeFirstPaint(page)
		if err != nil {
			fail(c, 500, "读取首页失败")
			return
		}
	} else {
		page = injectAppShell(page, renderHeader(path))
	}
	body := []byte(page)
	etag := etagFor(body)
	c.Header("ETag", etag)
	// 页面每次都随站点数据变化，只能协商缓存：ETag 命中省掉整个 HTML 的传输。
	// 304 也要带缓存策略，否则浏览器会把"不缓存"理解为下次必须重新下载整套元信息。
	c.Header("Cache-Control", "no-cache")
	if matchesETag(c.GetHeader("If-None-Match"), etag) {
		c.Status(http.StatusNotModified)
		return
	}
	// 软 404 收口：详情页记录不存在、未知路由都返回 404 状态码（前端仍渲染
	// notfound 视图，SPA 体验不变），爬虫不会把空壳页当作 200 有效页收录。
	status := http.StatusOK
	if meta.NotFound {
		status = http.StatusNotFound
	}
	c.Data(status, "text/html; charset=utf-8", body)
}

// etagFor 用 body 的 SHA1 生成强 ETag。注入 SEO 元信息之后的内容参与计算，
// 标题、摘要变了 ETag 就变，浏览器不会拿到旧页面。
func etagFor(body []byte) string {
	sum := sha1.Sum(body)
	return `"` + hex.EncodeToString(sum[:]) + `"`
}

// matchesETag 处理 If-None-Match：支持逗号分隔列表、W/ 弱校验前缀与 *。
func matchesETag(header, etag string) bool {
	for _, raw := range strings.Split(header, ",") {
		candidate := strings.TrimSpace(raw)
		if candidate == "" {
			continue
		}
		if candidate == "*" {
			return true
		}
		if strings.HasPrefix(candidate, "W/") {
			candidate = strings.TrimSpace(candidate[2:])
		}
		if candidate == etag {
			return true
		}
	}
	return false
}
