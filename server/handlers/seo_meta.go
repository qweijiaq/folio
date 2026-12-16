package handlers

import (
	"encoding/json"
	"fmt"
	"folio/server/models"
	"html"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type pageMeta struct {
	Title       string
	Description string
	Image       string
	Type        string
	URL         string
	Published   string
	Modified    string
	Tags        []string
	JSONLD      any
	NoIndex     bool
	// NotFound 表示这条地址不该是 200：未知路由，或详情页对应的记录不存在。
	// ServeIndex 据此把响应码降成 404，避免爬虫把空壳页当成有效页面收录。
	NotFound bool
}

// pageMetaFor 根据请求路径生成页面标题、描述与分享元数据。
func (a *API) pageMetaFor(c *gin.Context, path string) pageMeta {
	path = strings.TrimSuffix(path, "/")
	if path == "" {
		path = "/"
	}
	base := a.publicBaseURL(c)
	name, description := a.siteMeta()
	image := base + "/api/art/cover.png?seed=folio-site&kind=site"
	meta := pageMeta{
		Title:       "",
		Description: description,
		Image:       image,
		Type:        "website",
		URL:         base + path,
	}

	switch {
	case path == "/" || path == "":
		meta.Title = name
	case path == "/articles" || path == "/articles/":
		meta.Title = "文章"
		meta.Description = "较长的思考、读书笔记，以及一些还没想清楚的问题。"
		meta.Image = base + "/api/art/cover.png?seed=articles&kind=site"
	case path == "/docs" || path == "/docs/":
		meta.Title = "知识库"
		meta.Description = "按主题整理的长期笔记：手册、速查、清单。"
		meta.Image = base + "/api/art/cover.png?seed=docs&kind=site"
	case path == "/series":
		meta.Title = "合集"
		meta.Image = base + "/api/art/cover.png?seed=series&kind=site"
		meta.Description = "按系列读的文章合集。"
		var titles []string
		if err := a.DB.Model(&models.Series{}).Order("created_at DESC, id DESC").
			Limit(3).Pluck("title", &titles).Error; err == nil {
			if joined := joinTitles(titles, 3); joined != "" {
				meta.Description = clipText("按系列读的文章合集："+joined, 100)
			}
		}
	case strings.HasPrefix(path, "/series/"):
		// 查库失败也要有可读标题，不能把空标题交给分享卡片。
		meta.Title = "合集"
		meta.Description = "按系列读的文章合集。"
		meta.Image = base + "/api/art/cover.png?seed=series&kind=site"
		if id, err := strconv.ParseUint(strings.TrimPrefix(path, "/series/"), 10, 64); err == nil {
			var series models.Series
			if err := a.DB.First(&series, id).Error; err == nil {
				meta.Title = series.Title
				if desc := strings.TrimSpace(series.Description); desc != "" {
					meta.Description = clipText(desc, 100)
				}
				meta.Image = fmt.Sprintf("%s/api/art/cover.png?seed=series-%d&kind=site", base, series.ID)
			} else {
				meta.NotFound = true
				meta.NoIndex = true
			}
		} else {
			meta.NotFound = true
			meta.NoIndex = true
		}
	case path == "/search/ask":
		meta.Title = "搜索 · AI 回答"
		meta.NoIndex = true
	case path == "/search" || strings.HasPrefix(path, "/search/"):
		meta.Title = "搜索"
		meta.NoIndex = true
	case strings.HasSuffix(path, "/edit"):
		meta.Title = "编辑"
		meta.NoIndex = true
	case strings.HasPrefix(path, "/articles/"):
		id, err := strconv.ParseUint(strings.TrimPrefix(path, "/articles/"), 10, 64)
		if err == nil {
			var doc models.Document
			if err := a.DB.Preload("Category").Preload("Author").Where("id = ? AND kind = ? AND status = ?", id, models.KindArticle, models.StatusPublished).First(&doc).Error; err == nil {
				a.fillDocumentMeta(&meta, base, &doc)
			} else {
				// 记录不存在/未发布：404，别让空壳页带 canonical 被收录。
				meta.NotFound = true
				meta.NoIndex = true
			}
		} else {
			meta.NotFound = true
			meta.NoIndex = true
		}
	case strings.HasPrefix(path, "/docs/"):
		id, err := strconv.ParseUint(strings.TrimPrefix(path, "/docs/"), 10, 64)
		if err == nil {
			var doc models.Document
			if err := a.DB.Preload("Category").Preload("Author").Where("id = ? AND kind = ? AND status = ?", id, models.KindDoc, models.StatusPublished).First(&doc).Error; err == nil {
				if a.docIsPrivate(doc.ID) {
					meta.Title = "文档"
					meta.NoIndex = true
				} else {
					a.fillDocumentMeta(&meta, base, &doc)
				}
			} else {
				meta.NotFound = true
				meta.NoIndex = true
			}
		} else {
			meta.NotFound = true
			meta.NoIndex = true
		}
	case strings.HasPrefix(path, "/u/"):
		username := strings.TrimPrefix(path, "/u/")
		var user models.User
		if err := a.DB.Where("lower(username) = lower(?)", username).First(&user).Error; err == nil {
			meta.Title = user.Nickname
			meta.Description = user.Bio
			if meta.Description == "" {
				meta.Description = name + " 的读者主页"
			}
			meta.Type = "profile"
			meta.Image = base + "/api/art/cover.png?seed=" + url.QueryEscape(user.Username) + "&kind=user"
			meta.URL = base + "/u/" + url.PathEscape(user.Username)
			meta.JSONLD = map[string]any{
				"@context": "https://schema.org",
				"@type":    "ProfilePage",
				"mainEntity": map[string]any{
					"@type":         "Person",
					"name":          user.Nickname,
					"alternateName": user.Username,
					"description":   user.Bio,
					"url":           meta.URL,
				},
			}
		} else {
			meta.NotFound = true
			meta.NoIndex = true
		}
	case strings.HasPrefix(path, "/ask"):
		meta.Title = "问 AI"
		meta.NoIndex = true
	case strings.HasPrefix(path, "/login"):
		meta.Title = "登录"
		meta.NoIndex = true
	case strings.HasPrefix(path, "/register"):
		meta.Title = "注册"
		meta.NoIndex = true
	case strings.HasPrefix(path, "/forgot"):
		meta.Title = "找回密码"
		meta.NoIndex = true
	case path == "/me" || strings.HasPrefix(path, "/me/"):
		meta.Title = "我的"
		meta.NoIndex = true
	case strings.HasPrefix(path, "/write"):
		meta.Title = "写作"
		meta.NoIndex = true
	case strings.HasPrefix(path, "/publish"):
		meta.Title = "写作 · 导入"
		meta.NoIndex = true
	case strings.HasPrefix(path, "/messages"):
		meta.Title = "消息"
		meta.NoIndex = true
	case strings.HasPrefix(path, "/admin"):
		meta.Title = "管理后台"
		meta.NoIndex = true
	}
	// 兜底：以上所有分支都会设置标题（哪怕只是站名），标题仍为空说明这条路径
	// 没有任何分支认领——未知路由不该以 200 返回 SPA 壳。前端 notfound 视图
	// 仍会渲染，但状态码先由服务端说清。
	if meta.Title == "" {
		meta.NotFound = true
		meta.NoIndex = true
	}
	// 404 页不带 canonical：自指 canonical 正是"软 404"的毒点，会把死链固化成
	// 规范地址。og:url 一并清空，只留 noindex 与通用分享图。
	if meta.NotFound {
		meta.URL = ""
	}
	return meta
}

// joinTitles 把标题列表用「、」连成一个可读的摘要片段，最多取 limit 个。
func joinTitles(titles []string, limit int) string {
	kept := make([]string, 0, limit)
	for _, title := range titles {
		if trimmed := strings.TrimSpace(title); trimmed != "" {
			kept = append(kept, trimmed)
		}
		if len(kept) == limit {
			break
		}
	}
	return strings.Join(kept, "、")
}

// fillDocumentMeta 使用文档内容补全页面元数据。
func (a *API) fillDocumentMeta(meta *pageMeta, base string, doc *models.Document) {
	meta.Title = doc.Title
	meta.Description = doc.Abstract
	if strings.TrimSpace(meta.Description) == "" {
		meta.Description = plainText(doc.Content, plainTextLimit)
	}
	meta.Description = clipText(meta.Description, 160)
	section := "articles"
	articleType := "BlogPosting"
	if doc.Kind == models.KindDoc {
		section = "docs"
		articleType = "TechArticle"
	}
	meta.Type = "article"
	meta.URL = fmt.Sprintf("%s/%s/%d", base, section, doc.ID)
	meta.Image = fmt.Sprintf("%s/api/art/cover.png?seed=doc-%d&kind=%s", base, doc.ID, doc.Kind)
	published := doc.CreatedAt
	if doc.PublishedAt != nil {
		published = *doc.PublishedAt
	}
	meta.Published = published.Format(time.RFC3339)
	meta.Modified = doc.UpdatedAt.Format(time.RFC3339)
	meta.Tags = doc.Tags
	meta.JSONLD = map[string]any{
		"@context":         "https://schema.org",
		"@type":            articleType,
		"headline":         doc.Title,
		"description":      meta.Description,
		"datePublished":    meta.Published,
		"dateModified":     meta.Modified,
		"mainEntityOfPage": meta.URL,
		"image":            meta.Image,
		"author": map[string]any{
			"@type": "Person",
			"name":  doc.Author.Nickname,
			"url":   base + "/u/" + url.PathEscape(doc.Author.Username),
		},
	}
	if doc.Category != nil {
		meta.JSONLD.(map[string]any)["articleSection"] = doc.Category.Name
	}
	if len(doc.Tags) > 0 {
		meta.JSONLD.(map[string]any)["keywords"] = strings.Join(doc.Tags, ",")
	}
}

// tagsHTML 生成 Meta 与 Open Graph 标签。
func (m pageMeta) tagsHTML(name string) string {
	title := m.Title
	if title == "" {
		title = name
	} else if title != name {
		title = title + " · " + name
	}
	var b strings.Builder
	writeMeta := func(attr, key, value string) {
		if value == "" {
			return
		}
		fmt.Fprintf(&b, `<meta %s="%s" content="%s">`+"\n", attr, key, html.EscapeString(value))
	}
	writeMeta("name", "description", m.Description)
	if m.NoIndex {
		writeMeta("name", "robots", "noindex, nofollow")
	} else {
		writeMeta("name", "robots", "index, follow")
	}
	writeMeta("property", "og:site_name", name)
	writeMeta("property", "og:title", title)
	writeMeta("property", "og:description", m.Description)
	writeMeta("property", "og:type", m.Type)
	writeMeta("property", "og:url", m.URL)
	writeMeta("property", "og:image", m.Image)
	// 分享图本身是生成的纸面底图，把标题写进 alt，读屏与降级场景才知道图在讲什么。
	imageAlt := m.Title
	if imageAlt == "" {
		imageAlt = name
	}
	writeMeta("property", "og:image:alt", imageAlt)
	writeMeta("property", "og:image:width", "1200")
	writeMeta("property", "og:image:height", "630")
	writeMeta("property", "og:locale", "zh_CN")
	writeMeta("name", "twitter:card", "summary_large_image")
	writeMeta("name", "twitter:title", title)
	writeMeta("name", "twitter:description", m.Description)
	writeMeta("name", "twitter:image", m.Image)
	if m.Published != "" {
		writeMeta("property", "article:published_time", m.Published)
	}
	if m.Modified != "" {
		writeMeta("property", "article:modified_time", m.Modified)
	}
	for _, tag := range m.Tags {
		writeMeta("property", "article:tag", tag)
	}
	if m.URL != "" {
		fmt.Fprintf(&b, `<link rel="canonical" href="%s">`+"\n", html.EscapeString(m.URL))
	}
	if m.JSONLD != nil {
		if data, err := json.Marshal(m.JSONLD); err == nil {
			safe := strings.ReplaceAll(string(data), "</", "<\\/")
			fmt.Fprintf(&b, `<script id="folio-page-jsonld" type="application/ld+json">%s</script>`+"\n", safe)
		}
	}
	return b.String()
}

// injectPageMeta 将页面元数据注入首页 HTML 模板。
func injectPageMeta(document, tags, title string) string {
	if start := strings.Index(document, "<title>"); start >= 0 {
		if end := strings.Index(document[start:], "</title>"); end >= 0 {
			document = document[:start] + "<title>" + html.EscapeString(title) + "</title>" + document[start+end+len("</title>"):]
		}
	}
	const marker = "<!--folio:meta-->"
	if strings.Contains(document, marker) {
		return strings.Replace(document, marker, tags, 1)
	}
	if idx := strings.Index(document, "</head>"); idx >= 0 {
		return document[:idx] + tags + document[idx:]
	}
	return document
}

// contentPath 返回一条内容的规范地址：文章和文档都有单篇页。
// 与前端 web/src/utils/kinds.js 的 kindDetailPath 同口径，两边改动要一起改。
func contentPath(kind string, id uint) string {
	switch kind {
	case models.KindDoc:
		return "/docs/" + strconv.FormatUint(uint64(id), 10)
	}
	return "/articles/" + strconv.FormatUint(uint64(id), 10)
}

// redirectKindMismatch 处理「kind 与地址段不符」的内容页。
// 在 HTML 层给 302，规范地址只保留一个；页面内的守卫（ArticleDetail/DocDetail）
// 负责浏览器端二次进入时的兜底。
func (a *API) redirectKindMismatch(c *gin.Context, path string) bool {
	var wantKind string
	switch {
	case strings.HasPrefix(path, "/articles/"):
		wantKind = models.KindArticle
	case strings.HasPrefix(path, "/docs/"):
		wantKind = models.KindDoc
	default:
		return false
	}
	raw := path[strings.LastIndex(path, "/")+1:]
	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || id == 0 {
		return false
	}
	var doc models.Document
	if err := a.DB.Select("id", "kind").
		Where("id = ? AND status = ?", uint(id), models.StatusPublished).
		First(&doc).Error; err != nil {
		return false
	}
	if !models.IsContentKind(doc.Kind) {
		c.Redirect(http.StatusFound, "/articles")
		return true
	}
	if doc.Kind == wantKind {
		return false
	}
	c.Redirect(http.StatusFound, contentPath(doc.Kind, doc.ID))
	return true
}

// ServeIndex 返回带服务端 SEO 元信息的 index.html，爬虫不执行 JS 也能读到标题、
// 摘要、分享图和 canonical。
