package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"strconv"
	"strings"
	"time"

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

func stringOf(v any) string {
	s, _ := v.(string)
	return s
}

// renderHomeShell 输出与 web/src/views/Home.vue 同构的单屏门面：
// 标语、山水插画（与 HomePathArt.vue 同一份标记）与三个出口。
// 作者介绍不再上首页；入口由按钮与顶部导航承担，爬虫沿导航与 sitemap 收录内页。
// 所有来自数据库的文本走 html/template 自动转义。
func renderHomeShell(payload gin.H) template.HTML {
	var b bytes.Buffer
	site := asMap(payload["site"])
	owner := asMap(site["owner"])

	b.WriteString(`<div class="page home-page"><section class="hero"><div class="hero-inner">`)
	// 题签与 h1 class 与 Home.vue 同构：水合后不跳版。
	fmt.Fprintf(&b, `<p class="hero-kicker"><span class="hero-kicker-line" aria-hidden="true"></span><span>%s · 思考、笔记与知识库</span></p>`,
		template.HTMLEscapeString(stringOf(site["name"])))
	b.WriteString(`<h1 class="hero-title">把零散的思考<br />整理成<span class="hero-accent">可重访</span>的路径。</h1>`)
	b.WriteString(homeArt)
	b.WriteString(`<div class="hero-actions">`)
	b.WriteString(`<a href="/articles" class="btn btn-primary">开始阅读<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12h14"/><path d="m13 6 6 6-6 6"/></svg></a>`)
	b.WriteString(`<a href="/docs" class="btn btn-ghost">查看文档</a>`)
	if github := strings.TrimSpace(stringOf(owner["github"])); github != "" {
		fmt.Fprintf(&b, `<a href="%s" class="btn btn-ghost hero-github" rel="noopener">GitHub</a>`, template.HTMLEscapeString(github))
	}
	b.WriteString(`</div></div></section></div>`)
	return template.HTML(b.String())
}

// 首屏与 HomePathArt.vue 共用 home.css 和静态画稿。
const homeArt = `<div class="home-art" role="img" aria-label="远山云雾间，飞鸟掠过落日，一叶扁舟行于江上">
    <span class="art-sun"></span>
    <span class="art-ridges"></span>
    <span class="art-skiff"></span>
  </div>`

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

func fallbackName(value string) string {
	if value == "" {
		return "读者"
	}
	return value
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

func trimZero(value string) string {
	return strings.TrimSuffix(value, ".0")
}

// injectHomeShell 把首屏骨架塞进 SPA 挂载点。找不到 <div id="app"></div> 时
// 原样返回，让 index.html 的异常结构不会把整页变成空白。
func injectHomeShell(document string, shell template.HTML) string {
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

// injectHomeFirstPaint 为首页拼出「门面骨架 + 站点引导数据」。首页已静态化，
// 只读 site_setting 一行，不再查询内容表。渲染失败记日志并返回原文档：
// 首屏直出是增益，不是可用性前提。
func (a *API) injectHomeFirstPaint(c *gin.Context, document string) string {
	site := a.siteInfo()
	boot, err := json.Marshal(gin.H{"site": site})
	if err != nil {
		log.Printf("首页引导数据序列化失败，回落原始 index: %v", err)
		return document
	}
	page := injectHomeShell(document, renderHomeShell(gin.H{"site": site}))
	return injectBootData(page, boot)
}
