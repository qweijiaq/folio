package handlers

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log"
	"strconv"
	"strings"
	"time"

	"folio/server/models"

	"github.com/gin-gonic/gin"
)

// bootScript 是首屏引导数据的选择器 id。内容用 <script type="application/json">
// 承载：CSP 的 script-src 'self' 不允许内联执行，而 JSON 数据块不执行，合法；
// 前端 readBoot() 读同一 id 完成水合。
const bootScriptID = "folio-boot"

// numberFrom 兼容 gin.H 里整数/浮点混装（JSON 路径是 int64，某些赋值路径是 int）。
func numberFrom(v any) int64 {
	switch n := v.(type) {
	case int:
		return int64(n)
	case int64:
		return n
	case float64:
		return int64(n)
	case uint:
		return int64(n)
	}
	return 0
}

// asMap 兼容 gin.H（命名类型）与 map[string]any 两种动态类型，
// 直接断言 map[string]any 在 gin.H 上会失败。
func asMap(v any) map[string]any {
	switch m := v.(type) {
	case gin.H:
		return m
	case map[string]any:
		return m
	}
	return nil
}

// stringOf 将任意值安全转换为字符串。
func stringOf(v any) string {
	s, _ := v.(string)
	return s
}

//go:embed header.gohtml
var headerHTML string

var headerTemplate = template.Must(template.New("header").Parse(headerHTML))

func renderHeader(path string) template.HTML {
	section, _, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
	if section == "series" {
		section = "articles"
	}
	var b bytes.Buffer
	if err := headerTemplate.Execute(&b, struct{ Section, Path string }{section, path}); err != nil {
		log.Printf("渲染顶栏失败: %v", err)
		return ""
	}
	return template.HTML(b.String())
}

//go:embed frontpage.gohtml
var frontpageHTML string

var frontpageTemplate = template.Must(template.New("frontpage").Parse(frontpageHTML))

func renderHomeShell(payload gin.H) template.HTML {
	var b bytes.Buffer
	b.WriteString(string(renderHeader("/")))
	if err := frontpageTemplate.Execute(&b, payload); err != nil {
		log.Printf("渲染首页失败: %v", err)
		return ""
	}
	return template.HTML(b.String())
}

// 先从已发布文章中选头条，再按列表置顶和发布时间排序。固定文章不可见时自然回退。
const homeArticleOrder = "CASE WHEN id = (SELECT home_lead_id FROM site_settings WHERE id = 1) THEN 1 ELSE 0 END DESC, pinned DESC"

// 首屏只读取公开列表使用的字段，不将正文、附件或未发布的修改写入 HTML。
func (a *API) frontpageData() (gin.H, error) {
	if data, ok := a.frontpage.get(); ok {
		return data, nil
	}
	visibility := a.docVisibility(nil)
	if visibility.failed {
		return nil, errors.New("读取文档可见性失败")
	}
	hidden := []uint{}
	for id := range visibility.nodes {
		if !visibility.visible[id] {
			hidden = append(hidden, id)
		}
	}
	data := gin.H{}
	for _, section := range []struct {
		key, kind string
		limit     int
	}{{"articles", models.KindArticle, 5}, {"docs", models.KindDoc, 6}} {
		q := a.DB.Select("id", "title", "abstract", "category_id", "created_at", "published_at", "view_count").Preload("Category").
			Where("status = ? AND kind = ?", models.StatusPublished, section.kind)
		if section.kind == models.KindDoc {
			q = q.Where("search_hidden = ? AND private = ?", false, false)
			if len(hidden) > 0 {
				q = q.Where("id NOT IN ?", hidden)
			}
		} else {
			q = q.Order(homeArticleOrder)
		}
		var rows []models.Document
		if err := q.Order("COALESCE(published_at, created_at) DESC, id DESC").Limit(section.limit).Find(&rows).Error; err != nil {
			return nil, err
		}
		cards := make([]gin.H, 0, len(rows))
		for _, row := range rows {
			at := row.CreatedAt
			if row.PublishedAt != nil {
				at = *row.PublishedAt
			}
			card := gin.H{
				"id": row.ID, "title": row.Title, "abstract": row.Abstract,
				"publishedAt": at, "dateLabel": shellTimeAgo(at),
				"viewCount": row.ViewCount, "viewsLabel": formatCount(int64(row.ViewCount)),
			}
			if row.Category != nil {
				card["category"] = gin.H{"name": row.Category.Name}
			}
			cards = append(cards, card)
		}
		data[section.key] = cards
	}
	// 与 HomeProjects 的稳定分组顺序一致，同组沿用项目列表的人工排序。
	var projects []models.Project
	if err := a.DB.Select("id", "title", "summary", "outcome", "url", "repo_url", "status", "featured").Where("visible = ?", true).
		Order("CASE WHEN status = 'archived' THEN 2 WHEN featured THEN 0 ELSE 1 END").Order(projectOrder).Find(&projects).Error; err != nil {
		return nil, err
	}
	items := make([]gin.H, 0, len(projects))
	for _, p := range projects {
		items = append(items, gin.H{"id": p.ID, "title": p.Title, "summary": p.Summary, "outcome": p.Outcome,
			"url": p.URL, "repoURL": p.RepoURL, "status": p.Status, "featured": p.Featured})
	}
	data["projects"] = items
	a.frontpage.put(data)
	return data, nil
}

// shellTimeAgo 把 ISO 时间渲染成与前端 timeAgo 同口径的相对时间，
// 保证「最近更新 X 天前」在禁 JS 首屏与水合之后是同一句话。
// 入参可能来自 gin.H（string）或已解析的 time.Time，无法识别时返回空串。
func shellTimeAgo(v any) string {
	var at time.Time
	switch value := v.(type) {
	case string:
		parsed, err := time.Parse(time.RFC3339, value)
		if err != nil {
			return ""
		}
		at = parsed
	case time.Time:
		at = value
	default:
		return ""
	}
	if at.IsZero() {
		return ""
	}
	return timeAgoText(time.Since(at), at)
}

// timeAgoText 与 web/src/utils/format.js 的 timeAgo 分档保持一致：
// 刚刚 / N 分钟前 / N 小时前 / N 天前，超过 30 天回落 yyyy.mm.dd 短日期。
func timeAgoText(diff time.Duration, at time.Time) string {
	switch {
	case diff < time.Minute:
		return "刚刚"
	case diff < time.Hour:
		return fmt.Sprintf("%d 分钟前", int(diff/time.Minute))
	case diff < 24*time.Hour:
		return fmt.Sprintf("%d 小时前", int(diff/time.Hour))
	case diff < 30*24*time.Hour:
		return fmt.Sprintf("%d 天前", int(diff/(24*time.Hour)))
	}
	return at.Format("2006.01.02")
}

// shellCardDate 取卡片日期（优先发布时间），与前端 shortDate 的 yyyy.mm.dd 同口径。
func shellCardDate(card map[string]any) string {
	if at, ok := card["publishedAt"].(*time.Time); ok && at != nil {
		if !at.IsZero() {
			return at.Format("2006.01.02")
		}
	}
	at, _ := card["createdAt"].(time.Time)
	if at.IsZero() {
		return ""
	}
	return at.Format("2006.01.02")
}

// formatCount 与前端 utils/format.js 的 formatNumber 同口径（k/w 缩写），
// 保证 SSR 首帧与 hydration 后的数字一致，不出现跳字。
func formatCount(n int64) string {
	if n >= 10000 {
		return trimZero(strconv.FormatFloat(float64(n)/10000, 'f', 1, 64)) + "w"
	}
	if n >= 1000 {
		return trimZero(strconv.FormatFloat(float64(n)/1000, 'f', 1, 64)) + "k"
	}
	return strconv.FormatInt(n, 10)
}

// trimZero 去掉小数末尾多余的零。
func trimZero(value string) string {
	return strings.TrimSuffix(value, ".0")
}

// injectAppShell 把首屏骨架塞进 SPA 挂载点。找不到 <div id="app"></div> 时
// 原样返回，让 index.html 的异常结构不会把整页变成空白。
func injectAppShell(document string, shell template.HTML) string {
	const marker = `<div id="app"></div>`
	if !strings.Contains(document, marker) {
		return document
	}
	return strings.Replace(document, marker, `<div id="app">`+string(shell)+`</div>`, 1)
}

// escapeJSONForHTML 把 JSON 里能提前闭合 <script> 的字符替换成 Unicode 转义。
// 必须在 json.Marshal 之后做，替换结果仍是合法 JSON（\u003c 就是 '<'）。
func escapeJSONForHTML(data []byte) []byte {
	out := bytes.NewBuffer(make([]byte, 0, len(data)))
	for _, r := range string(data) {
		switch r {
		case '<':
			out.WriteString(`\u003c`)
		case '>':
			out.WriteString(`\u003e`)
		case '&':
			out.WriteString(`\u0026`)
		default:
			out.WriteRune(r)
		}
	}
	return out.Bytes()
}

// injectBootData 在 </body> 前插入引导数据块；没有 </body> 时退到文末。
func injectBootData(document string, bootJSON []byte) string {
	script := fmt.Sprintf(`<script type="application/json" id="%s">%s</script>`, bootScriptID, escapeJSONForHTML(bootJSON))
	if idx := strings.LastIndex(document, "</body>"); idx >= 0 {
		return document[:idx] + script + document[idx:]
	}
	return document + script
}

// 首页 HTML 与 Vue 共用同一份公开快照。
func (a *API) injectHomeFirstPaint(document string) (string, error) {
	home, err := a.frontpageData()
	if err != nil {
		return "", err
	}
	payload := gin.H{"site": a.siteInfo(), "home": home}
	boot, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return injectBootData(injectAppShell(document, renderHomeShell(payload)), boot), nil
}
