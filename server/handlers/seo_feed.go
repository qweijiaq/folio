package handlers

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"folio/server/art"
	"folio/server/models"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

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

// publicBaseURL 返回站点对外访问的基础地址。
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

// siteMeta 读取站点名称与描述，缺失时使用默认文案。
func (a *API) siteMeta() (name, description string) {
	setting := a.siteSetting()
	return settingText(setting.SiteName, a.Cfg.SiteName), settingText(setting.SiteDesc, a.Cfg.SiteDesc)
}

// RSSFeed 输出站点文章的 RSS 订阅源。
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

// Sitemap 输出站点地图 XML。
func (a *API) Sitemap(c *gin.Context) {
	base := a.publicBaseURL(c)
	urls := []sitemapURL{
		{Loc: base + "/", ChangeFreq: "daily", Priority: "1.0"},
		{Loc: base + "/articles", ChangeFreq: "daily", Priority: "0.9"},
		{Loc: base + "/docs", ChangeFreq: "weekly", Priority: "0.8"},
		{Loc: base + "/series", ChangeFreq: "weekly", Priority: "0.6"},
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

// Robots 输出遵循抓取规则的 robots.txt。
func (a *API) Robots(c *gin.Context) {
	base := a.publicBaseURL(c)
	body := strings.Join([]string{
		"User-agent: *",
		"Allow: /",
		"Allow: /api/art/",
		"Disallow: /api/",
		"Disallow: /admin",
		"Disallow: /me$",
		"Disallow: /messages",
		"Disallow: /write",
		"Disallow: /publish",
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

// coverCacheKey 生成封面图的缓存键。
func coverCacheKey(seed, kind string) string {
	sum := sha256.Sum256([]byte(seed + "\x00" + kind))
	return hex.EncodeToString(sum[:16])
}

// coverCacheGet 读取缓存中的封面图。
func coverCacheGet(key string) []byte {
	coverCache.Lock()
	defer coverCache.Unlock()
	return coverCache.data[key]
}

// coverCachePut 写入封面图缓存并淘汰过期项。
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

// CoverPNG 生成并返回文档 PNG 封面。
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
