package handlers

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"folio/server/art"
	"folio/server/models"

	"github.com/gin-gonic/gin"
)

type rssFeed struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	Channel rssChannel `xml:"channel"`
}

type rssChannel struct {
	Title         string    `xml:"title"`
	Link          string    `xml:"link"`
	Description   string    `xml:"description"`
	Language      string    `xml:"language"`
	LastBuildDate string    `xml:"lastBuildDate"`
	Generator     string    `xml:"generator"`
	Image         *rssImage `xml:"image,omitempty"`
	Items         []rssItem `xml:"item"`
}

type rssImage struct {
	URL   string `xml:"url"`
	Title string `xml:"title"`
	Link  string `xml:"link"`
}

type rssItem struct {
	Title       string   `xml:"title"`
	Link        string   `xml:"link"`
	GUID        string   `xml:"guid"`
	Description string   `xml:"description"`
	PubDate     string   `xml:"pubDate"`
	Categories  []string `xml:"category,omitempty"`
}

type sitemapURLSet struct {
	XMLName xml.Name     `xml:"urlset"`
	Xmlns   string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

type sitemapURL struct {
	Loc        string `xml:"loc"`
	LastMod    string `xml:"lastmod,omitempty"`
	ChangeFreq string `xml:"changefreq,omitempty"`
	Priority   string `xml:"priority,omitempty"`
}

func (a *API) publicBaseURL(c *gin.Context) string {
	if siteURL := strings.TrimRight(strings.TrimSpace(a.Cfg.SiteURL), "/"); siteURL != "" {
		return siteURL
	}
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	host := c.Request.Host
	// 转发头只有在请求确实经过受信代理时才可信：
	// ClientIP() 与 RemoteIP() 不一致，说明 Gin 从受信来源解析出了真实客户端地址。
	fromTrustedProxy := c.ClientIP() != c.RemoteIP()
	if fromTrustedProxy {
		if proto := cleanForwardedValue(c.GetHeader("X-Forwarded-Proto")); proto == "http" || proto == "https" {
			scheme = proto
		}
		if forwarded := cleanForwardedValue(c.GetHeader("X-Forwarded-Host")); forwarded != "" {
			host = forwarded
		}
	}
	// 最终 host 做一次清洗，脏值回退到请求本身的 Host。
	if !validHostValue(host) {
		host = c.Request.Host
	}
	return scheme + "://" + host
}

// cleanForwardedValue 取转发头的第一个值并去掉首尾空白。
func cleanForwardedValue(raw string) string {
	if raw == "" {
		return ""
	}
	return strings.TrimSpace(strings.Split(raw, ",")[0])
}

// validHostValue 拒绝带路径、换行、空格的 host，避免拼出畸形的 RSS/sitemap 链接。
func validHostValue(host string) bool {
	if host == "" {
		return false
	}
	if strings.ContainsAny(host, "/\\\r\n \t") {
		return false
	}
	return true
}

func (a *API) siteMeta() (name, description string) {
	setting := a.siteSetting()
	return settingText(setting.SiteName, a.Cfg.SiteName), settingText(setting.SiteDesc, a.Cfg.SiteDesc)
}

// aboutDescription 返回关于页的 meta 描述。关于页讲的是「人」不是产品功能，
// 所以站主自述优先（与 web/src/views/About.vue 的 usePageMeta 同口径），
// 没写自述才回落一句中性文案；站主名取不到时用站名，避免出现空主语。
func (a *API) aboutDescription(siteName string) string {
	setting := a.siteSetting()
	// 自述可能来自多行文本框，压成一行再截断，免得 meta content 里带换行。
	if bio := strings.Join(strings.Fields(setting.OwnerBio), " "); bio != "" {
		return clipText(bio, 120)
	}
	ownerName := strings.TrimSpace(settingText(setting.SiteOwner, a.Cfg.SiteOwner))
	if ownerName == "" {
		ownerName = siteName
	}
	return fmt.Sprintf("了解 %s：在做的事、擅长领域、精选作品与联系方式。", ownerName)
}

func (a *API) RSSFeed(c *gin.Context) {
	base := a.publicBaseURL(c)
	name, description := a.siteMeta()

	var docs []models.Document
	// 读失败必须返回 5xx：返回一个"合法但空"的 feed 会让订阅者以为站内
	// 文章被清空，也把 DB 故障伪装成正常空状态。
	if err := a.DB.Preload("Category").Where("kind = ? AND status = ?", models.KindArticle, models.StatusPublished).
		Order("COALESCE(published_at, created_at) DESC, id DESC").Limit(30).Find(&docs).Error; err != nil {
		fail(c, http.StatusInternalServerError, "生成订阅失败")
		return
	}

	items := make([]rssItem, 0, len(docs))
	for _, doc := range docs {
		published := doc.CreatedAt
		if doc.PublishedAt != nil {
			published = *doc.PublishedAt
		}
		link := fmt.Sprintf("%s/articles/%d", base, doc.ID)
		categories := make([]string, 0, len(doc.Tags)+1)
		if doc.Category != nil {
			categories = append(categories, doc.Category.Name)
		}
		categories = append(categories, doc.Tags...)
		items = append(items, rssItem{
			Title:       doc.Title,
			Link:        link,
			GUID:        link,
			Description: doc.Abstract,
			PubDate:     published.Format(time.RFC1123Z),
			Categories:  categories,
		})
	}

	feed := rssFeed{
		Version: "2.0",
		Channel: rssChannel{
			Title:         name,
			Link:          base + "/",
			Description:   description,
			Language:      "zh-CN",
			LastBuildDate: time.Now().Format(time.RFC1123Z),
			Generator:     "知微 Folio",
			Image: &rssImage{
				URL:   base + "/api/art/cover.png?seed=folio-site&kind=site",
				Title: name,
				Link:  base + "/",
			},
			Items: items,
		},
	}
	payload, err := xml.MarshalIndent(feed, "", "  ")
	if err != nil {
		fail(c, http.StatusInternalServerError, "生成 RSS 失败")
		return
	}
	c.Header("Cache-Control", "public, max-age=600")
	c.Data(http.StatusOK, "application/rss+xml; charset=utf-8", append([]byte(xml.Header), payload...))
}

func (a *API) Sitemap(c *gin.Context) {
	base := a.publicBaseURL(c)
	urls := []sitemapURL{
		{Loc: base + "/", ChangeFreq: "daily", Priority: "1.0"},
		{Loc: base + "/articles", ChangeFreq: "daily", Priority: "0.9"},
		{Loc: base + "/docs", ChangeFreq: "weekly", Priority: "0.8"},
		{Loc: base + "/timeline", ChangeFreq: "weekly", Priority: "0.7"},
		{Loc: base + "/projects", ChangeFreq: "weekly", Priority: "0.7"},
		{Loc: base + "/series", ChangeFreq: "weekly", Priority: "0.6"},
		{Loc: base + "/about", ChangeFreq: "monthly", Priority: "0.6"},
		// 静态资源页都只有一个入口页（/media 的 13 个分类不单列），
		// 不写进来就只能靠站内链接被发现。
		{Loc: base + "/media", ChangeFreq: "weekly", Priority: "0.7"},
		{Loc: base + "/reading", ChangeFreq: "weekly", Priority: "0.6"},
		{Loc: base + "/faq", ChangeFreq: "monthly", Priority: "0.6"},
		{Loc: base + "/shouts", ChangeFreq: "daily", Priority: "0.5"},
		{Loc: base + "/questions", ChangeFreq: "daily", Priority: "0.5"},
		{Loc: base + "/collections", ChangeFreq: "weekly", Priority: "0.6"},
		{Loc: base + "/graph", ChangeFreq: "monthly", Priority: "0.5"},
		{Loc: base + "/links", ChangeFreq: "monthly", Priority: "0.5"},
		{Loc: base + "/changelog", ChangeFreq: "weekly", Priority: "0.5"},
		{Loc: base + "/reports", ChangeFreq: "monthly", Priority: "0.5"},
	}

	var docs []models.Document
	docQuery := a.DB.Select("id", "kind", "updated_at").
		Where("status = ?", models.StatusPublished).
		Where("kind IN ? AND (kind <> ? OR search_hidden = ?)",
			models.CoreKinds(), models.KindDoc, false)
	if hidden := a.hiddenDocIDs(nil); len(hidden) > 0 {
		docQuery = docQuery.Where("id NOT IN ?", hidden)
	}
	if err := docQuery.Order("updated_at DESC").Limit(50000).Find(&docs).Error; err != nil {
		fail(c, http.StatusInternalServerError, "生成 sitemap 失败")
		return
	}
	for _, doc := range docs {
		section := "articles"
		priority := "0.8"
		if doc.Kind == models.KindDoc {
			section = "docs"
			priority = "0.7"
		}
		urls = append(urls, sitemapURL{
			Loc:        fmt.Sprintf("%s/%s/%d", base, section, doc.ID),
			LastMod:    doc.UpdatedAt.Format("2006-01-02"),
			ChangeFreq: "monthly",
			Priority:   priority,
		})
	}

	// 合集页是公开可索引的，但数量由站点内容决定：查漏了会让整页静默缺席，
	// 所以同样检查错误再继续。
	var seriesList []models.Series
	if err := a.DB.Select("id", "updated_at").Order("created_at DESC, id DESC").Limit(5000).Find(&seriesList).Error; err != nil {
		fail(c, http.StatusInternalServerError, "生成 sitemap 失败")
		return
	}
	for _, item := range seriesList {
		urls = append(urls, sitemapURL{
			Loc:        fmt.Sprintf("%s/series/%d", base, item.ID),
			LastMod:    item.UpdatedAt.Format("2006-01-02"),
			ChangeFreq: "weekly",
			Priority:   "0.6",
		})
	}

	// 用户页没有内容量上限，且 sitemap 是公开资源：加 Limit 并检查错误，
	// 否则一次 DB 故障就会静默产出一份“用户页全消失”的 sitemap。
	var users []models.User
	if err := a.DB.Select("username", "updated_at").Order("id ASC").Limit(5000).Find(&users).Error; err != nil {
		fail(c, http.StatusInternalServerError, "生成 sitemap 失败")
		return
	}
	for _, user := range users {
		urls = append(urls, sitemapURL{
			Loc:        base + "/u/" + url.PathEscape(user.Username),
			LastMod:    user.UpdatedAt.Format("2006-01-02"),
			ChangeFreq: "weekly",
			Priority:   "0.4",
		})
	}

	set := sitemapURLSet{Xmlns: "http://www.sitemaps.org/schemas/sitemap/0.9", URLs: urls}
	payload, err := xml.MarshalIndent(set, "", "  ")
	if err != nil {
		fail(c, http.StatusInternalServerError, "生成 sitemap 失败")
		return
	}
	c.Header("Cache-Control", "public, max-age=600")
	c.Data(http.StatusOK, "application/xml; charset=utf-8", append([]byte(xml.Header), payload...))
}

func (a *API) Robots(c *gin.Context) {
	base := a.publicBaseURL(c)
	body := strings.Join([]string{
		"User-agent: *",
		"Allow: /",
		"Allow: /api/art/",
		"Disallow: /api/",
		"Disallow: /admin",
		// 用 `$` 锚定 /me 本身：robots 按前缀匹配，光写 /me 会连 /media 与
		// /media/:type 一起挡掉（两者都在 sitemap 里，自相矛盾）。客户端没有
		// /me/* 子路由，故不再补 /me/ 前缀。
		"Disallow: /me$",
		"Disallow: /messages",
		"Disallow: /write",
		"Disallow: /login",
		"Disallow: /register",
		"Disallow: /forgot",
		"Disallow: /search",
		"Disallow: /ask",
		"",
		"Sitemap: " + base + "/sitemap.xml",
		"",
	}, "\n")
	c.Header("Cache-Control", "public, max-age=600")
	c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(body))
}

// 分享图是按 seed 现画的 CPU 重活，而 seed 空间无界：既限流，也给缓存设上限。
const coverCacheLimit = 64

var coverCache = struct {
	sync.Mutex
	data  map[string][]byte
	order []string
}{data: make(map[string][]byte, coverCacheLimit)}

func coverCacheKey(seed, kind string) string {
	sum := sha256.Sum256([]byte(seed + "\x00" + kind))
	return hex.EncodeToString(sum[:16])
}

func coverCacheGet(key string) []byte {
	coverCache.Lock()
	defer coverCache.Unlock()
	return coverCache.data[key]
}

func coverCachePut(key string, data []byte) {
	coverCache.Lock()
	defer coverCache.Unlock()
	if _, ok := coverCache.data[key]; ok {
		return
	}
	if len(coverCache.order) >= coverCacheLimit {
		delete(coverCache.data, coverCache.order[0])
		coverCache.order = coverCache.order[1:]
	}
	coverCache.data[key] = data
	coverCache.order = append(coverCache.order, key)
}

func (a *API) CoverPNG(c *gin.Context) {
	seed := c.Query("seed")
	if seed == "" {
		seed = c.Query("title")
	}
	if seed == "" {
		seed = "folio"
	}
	if runeLen(seed) > 120 {
		seed = string([]rune(seed)[:120])
	}
	// 匿名端点 + 无界 seed：不限流的话，随机 seed 就能把 CPU 和内存打满。
	if ok, retry := a.Limiter.Allow(ipRateKey("cover", c.ClientIP()), 60, time.Minute); !ok {
		tooMany(c, retry)
		return
	}
	key := coverCacheKey(seed, c.Query("kind"))
	data := coverCacheGet(key)
	if data == nil {
		var err error
		data, err = art.CoverPNG(seed, c.Query("kind"))
		if err != nil {
			fail(c, http.StatusInternalServerError, "生成分享图失败")
			return
		}
		coverCachePut(key, data)
	}
	c.Header("Cache-Control", "public, max-age=604800")
	c.Data(http.StatusOK, "image/png", data)
}

// mediaTypeLabels 是资源类型的中文名，与 web/src/utils/media.js 的 MEDIA_TYPES.label
// 一一对应：分享卡片与浏览器标签用的就是客户端首屏那一份文案。
var mediaTypeLabels = map[string]string{
	models.AssetImage:       "图片作品集",
	models.AssetPhoto:       "摄影集",
	models.AssetGIF:         "动图",
	models.AssetInfographic: "信息图",
	models.AssetWallpaper:   "壁纸",
	models.AssetIconPack:    "图标素材包",
	models.AssetSticker:     "表情包",
	models.AssetColoring:    "涂色页",
	models.AssetVideo:       "视频",
	models.AssetAudio:       "音频播客",
	models.AssetSlides:      "幻灯片",
	models.AssetEbook:       "电子书",
	models.AssetDownload:    "资源下载",
}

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
	case path == "/projects":
		meta.Title = "项目"
		meta.Image = base + "/api/art/cover.png?seed=projects&kind=site"
		meta.Description = "项目墙：做过的东西、正在做的事，以及还能继续访问的入口。"
		// 摘要采样前三项标题：比一句通用文案更能说明这一页有什么。
		// 排序跟项目墙列表共用 projectOrder，摘要里点名的就是访客第一眼看到的那三条。
		var titles []string
		if err := a.DB.Model(&models.Project{}).Where("visible = ?", true).
			Order(projectOrder).Limit(3).Pluck("title", &titles).Error; err == nil {
			if joined := joinTitles(titles, 3); joined != "" {
				meta.Description = clipText("项目墙："+joined, 100)
			}
		}
	case path == "/timeline":
		meta.Title = "时间线"
		meta.Description = "按时间浏览全部文章与文档"
		meta.Image = base + "/api/art/cover.png?seed=timeline&kind=site"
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
	case path == "/about":
		meta.Title = "关于"
		// 关于页是「人」的页面：爬虫与禁 JS 首屏只看到这句描述，
		// 所以优先用站主自述（与客户端 usePageMeta 同口径），没有自述才回落中性文案。
		meta.Description = a.aboutDescription(name)
		meta.Image = base + "/api/art/cover.png?seed=about&kind=site"
		meta.JSONLD = map[string]any{
			"@context":    "https://schema.org",
			"@type":       "AboutPage",
			"name":        "关于" + name,
			"description": meta.Description,
			"url":         base + "/about",
		}
	case path == "/search" || strings.HasPrefix(path, "/search/"):
		meta.Title = "搜索"
		meta.NoIndex = true
	// 以下是"只有列表页、没有详情"的资源页：以前落到默认分支，浏览器标签
	// 与分享卡片只剩站名。文案与各视图 usePageMeta 逐字一致，水合后不跳变。
	case path == "/media" || strings.HasPrefix(path, "/media/"):
		// /media 与 /media/:type 共用一个视图，客户端把类型名当标题，
		// 这里也按类型取标签，水合后标题不会从"资源库"跳成具体类型名。
		mediaType := strings.TrimPrefix(strings.TrimPrefix(path, "/media"), "/")
		meta.Title = "资源库"
		meta.Description = "图片、摄影、视频、音频、幻灯片与可下载资料，都收在这里。"
		meta.Image = base + "/api/art/cover.png?seed=site-media&kind=site"
		if label, ok := mediaTypeLabels[mediaType]; ok {
			meta.Title = label
		}
	case path == "/reading":
		meta.Title = "书单影音"
		meta.Description = "读过的书、看过的片、听过的播客，带评分与短评。"
		meta.Image = base + "/api/art/cover.png?seed=site-reading&kind=site"
	case path == "/faq":
		meta.Title = "问答"
		meta.Description = "这个站的常见问题与回答，也会作为站内 AI 问答的语料。"
		meta.Image = base + "/api/art/cover.png?seed=site-faq&kind=site"
	case path == "/shouts":
		meta.Title = "留言墙"
		meta.Description = "路过可以留一句话，审核后公开。"
		meta.Image = base + "/api/art/cover.png?seed=site-shouts&kind=site"
	case path == "/questions":
		meta.Title = "提问箱"
		meta.Description = "有问题尽管问，站主会公开回答。"
		meta.Image = base + "/api/art/cover.png?seed=site-questions&kind=site"
	case path == "/collections":
		meta.Title = "策展"
		meta.Description = "按主题把文章、文档与媒体串起来，能一条路逛下去。"
		meta.Image = base + "/api/art/cover.png?seed=site-collections&kind=site"
	case strings.HasPrefix(path, "/collections/"):
		// 合集详情：未知/私有/待审的合集对爬虫也是 404，与 API 口径一致。
		meta.Title = "策展"
		meta.Description = "按主题把文章、文档与媒体串起来，能一条路逛下去。"
		meta.Image = base + "/api/art/cover.png?seed=site-collections&kind=site"
		if id, err := strconv.ParseUint(strings.TrimPrefix(path, "/collections/"), 10, 64); err == nil {
			var col models.Collection
			if err := a.DB.Where("id = ? AND visibility = ? AND status = ?", id, "public", models.ModerationApproved).
				First(&col).Error; err == nil {
				meta.Title = col.Title
				if desc := strings.TrimSpace(col.Description); desc != "" {
					meta.Description = clipText(desc, 100)
				}
				meta.Image = fmt.Sprintf("%s/api/art/cover.png?seed=collection-%d&kind=site", base, col.ID)
			} else {
				meta.NotFound = true
				meta.NoIndex = true
			}
		} else {
			meta.NotFound = true
			meta.NoIndex = true
		}
	case path == "/graph":
		meta.Title = "知识图谱"
		meta.Description = "把站内双向链接画成一张可拖拽的关系图：每篇内容是一个节点，引用关系是连线。"
		meta.Image = base + "/api/art/cover.png?seed=site-graph&kind=site"
	case path == "/links":
		meta.Title = "链接导航"
		meta.Description = "友链、常用工具与学习资源，可直接跳转。"
		meta.Image = base + "/api/art/cover.png?seed=site-links&kind=site"
	case path == "/changelog":
		meta.Title = "变更日志"
		meta.Description = "站点功能更新记录，按版本与日期归档。"
		meta.Image = base + "/api/art/cover.png?seed=site-changelog&kind=site"
	case path == "/reports":
		meta.Title = "报告"
		meta.Description = "以月或年为单位，把站点的成长摊开来讲，数字都来自真实统计。"
		meta.Image = base + "/api/art/cover.png?seed=site-reports&kind=site"
	// 外链作品墙：卡片指向七牛托管的图解长文 / 精读报告，两页文案与各自视图一致。
	case path == "/trajectory":
		meta.Title = "人生轨迹"
		meta.Description = "把一段人生摊在时间轴上：重要的选择、转折与之后的回声，画成可以慢慢读的图解长文。"
		meta.Image = base + "/api/art/cover.png?seed=site-trajectory&kind=site"
	case path == "/watch":
		meta.Title = "影音观止"
		meta.Description = "一段访谈、一部纪录片、一期播客，被拆成可扫读的精读报告：观点、脉络、值得停下来的地方。"
		meta.Image = base + "/api/art/cover.png?seed=site-watch&kind=site"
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

// contentPath 返回一条内容的规范地址：文章/文档有单篇页，问答/书单/报告只有列表页。
// 与前端 web/src/utils/kinds.js 的 kindDetailPath 同口径，两边改动要一起改。
func contentPath(kind string, id uint) string {
	switch kind {
	case models.KindDoc:
		return "/docs/" + strconv.FormatUint(uint64(id), 10)
	case models.KindFAQ:
		return "/faq"
	case models.KindReading:
		return "/reading"
	case models.KindReport:
		return "/reports"
	}
	return "/articles/" + strconv.FormatUint(uint64(id), 10)
}

// redirectKindMismatch 处理「kind 与地址段不符」的内容页。
// /articles/<faq-id> 这样的地址是能被构造出来的（外链、旧分享、手改 URL），
// 爬虫顺着抓时会把它当成一篇独立文章收录，与 /faq 里的同一条内容形成重复。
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
	if doc.Kind == wantKind {
		return false
	}
	c.Redirect(http.StatusFound, contentPath(doc.Kind, doc.ID))
	return true
}

// ServeIndex 返回带服务端 SEO 元信息的 index.html，爬虫不执行 JS 也能读到标题、
// 摘要、分享图和 canonical。
func (a *API) ServeIndex(c *gin.Context, dist string) {
	path := c.Request.URL.Path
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
	page := injectPageMeta(string(raw), meta.tagsHTML(name), title)
	// 首页首屏直出：Go 渲染 hero 骨架 + 引导数据，JS 未执行时也能看到完整首屏。
	// 注入必须发生在 ETag 计算之前，内容变化才会换 ETag；任一环节失败只回落原始
	// index（页面仍可用），绝不让首屏优化把首页变成 5xx。
	if path == "/" {
		page = a.injectHomeFirstPaint(c, page)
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
