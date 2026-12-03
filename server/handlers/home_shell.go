package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/url"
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

// renderHomeShell 输出与 web/src/views/Home.vue hero 段同构的标记。
// 只渲染 hero（身份行、文案、统计、置顶卡）；精选/最近文章/知识库/标签/CTA 仍由 JS 渲染。
// 所有来自数据库的文本走 html/template 自动转义，避免置顶标题里的标签逃逸。
func renderHomeShell(payload gin.H) template.HTML {
	var b bytes.Buffer
	site := asMap(payload["site"])
	description := stringOf(site["description"])
	owner := asMap(site["owner"])
	ownerName := stringOf(owner["name"])
	ownerBio := stringOf(owner["bio"])

	stats := asMap(payload["stats"])
	articles := numberFrom(stats["articles"])
	docs := numberFrom(stats["docs"])
	views := numberFrom(stats["views"])
	startYear := int(numberFrom(stats["startYear"]))
	if startYear == 0 {
		startYear = time.Now().Year()
	}

	featured := asMap(payload["featured"])

	b.WriteString(`<div class="page home-page"><section class="hero container">`)
	b.WriteString(`<div class="hero-copy">`)
	b.WriteString(`<p class="eyebrow">一个人的知识花园</p>`)
	// 身份行必须与前端 hero 同步直出：首屏要立刻回答「这是谁」，
	// 禁用 JS 的爬虫与首帧用户不该只看到一句 slogan。
	b.WriteString(renderOwnerLine(owner, ownerName, ownerBio))
	b.WriteString(`<h1>把零散的思考<br />整理成<span class="hero-accent">可重访<span class="rough-accent rough-accent--underline hero-underline" aria-hidden="true"></span></span>的路径。</h1>`)
	b.WriteString(`<p class="hero-lede">`)
	b.WriteString(template.HTMLEscapeString(description))
	b.WriteString(`</p><div class="hero-actions">`)
	b.WriteString(`<a href="/articles" class="btn btn-primary">开始阅读<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12h14"/><path d="m13 6 6 6-6 6"/></svg></a>`)
	b.WriteString(`<a href="/docs" class="btn btn-ghost">探索知识库</a>`)
	b.WriteString(`<a href="/projects" class="btn btn-ghost">项目</a>`)
	b.WriteString(`</div><dl class="hero-stats">`)
	fmt.Fprintf(&b, `<div><dt>文章</dt><dd>%d</dd></div>`, articles)
	fmt.Fprintf(&b, `<div><dt>文档</dt><dd>%d</dd></div>`, docs)
	fmt.Fprintf(&b, `<div><dt>阅读</dt><dd>%s</dd></div>`, template.HTMLEscapeString(formatCount(views)))
	fmt.Fprintf(&b, `<div><dt>开始于</dt><dd>%d</dd></div>`, startYear)
	b.WriteString(`</dl>`)
	// 「最近更新」也要直出：它和水印式 stats 一起构成可信度层，禁 JS 时不能只剩三个数字。
	if updated := shellTimeAgo(stats["lastUpdated"]); updated != "" {
		fmt.Fprintf(&b, `<p class="hero-updated">最近更新 %s</p>`, template.HTMLEscapeString(updated))
	}
	b.WriteString(`</div>`)

	if len(featured) > 0 {
		b.WriteString(`<a href="/articles/`)
		b.WriteString(strconv.FormatUint(uint64(numberFrom(featured["id"])), 10))
		b.WriteString(`" class="hero-feature">`)
		b.WriteString(`<div class="hero-feature-cover">`)
		fmt.Fprintf(&b, `<img class="cover-img" src="/api/art/cover.svg?seed=%d&amp;kind=%s" alt="%s" loading="lazy" decoding="async" />`,
			numberFrom(featured["id"]),
			template.HTMLEscapeString(stringOf(featured["kind"])),
			template.HTMLEscapeString(fmt.Sprintf("《%s》的手绘封面", stringOf(featured["title"]))))
		b.WriteString(`</div><div class="hero-feature-body">`)
		b.WriteString(`<span class="hero-feature-kicker">置顶文章</span>`)
		b.WriteString(`<h2>`)
		b.WriteString(template.HTMLEscapeString(stringOf(featured["title"])))
		b.WriteString(`</h2><p>`)
		b.WriteString(template.HTMLEscapeString(stringOf(featured["abstract"])))
		b.WriteString(`</p><div class="hero-feature-meta">`)
		author := asMap(featured["author"])
		authorNameValue := stringOf(author["nickname"])
		if authorNameValue == "" {
			authorNameValue = stringOf(author["username"])
		}
		fmt.Fprintf(&b, `<img class="avatar" src="/api/art/avatar.svg?seed=%s" width="24" height="24" alt="%s" loading="lazy" decoding="async" />`,
			template.HTMLEscapeString(url.QueryEscape(stringOf(author["username"]))),
			template.HTMLEscapeString(fmt.Sprintf("%s的手绘头像", fallbackName(authorNameValue))))
		fmt.Fprintf(&b, `<span>%s</span>`, template.HTMLEscapeString(fallbackName(authorNameValue)))
		b.WriteString(`<span class="meta-dot">·</span><span>`)
		b.WriteString(template.HTMLEscapeString(shellCardDate(featured)))
		b.WriteString(`</span><span class="meta-dot">·</span><span>`)
		b.WriteString(template.HTMLEscapeString(formatCount(numberFrom(featured["viewCount"]))))
		b.WriteString(` 阅读</span>`)
		if minutes := numberFrom(featured["readingMinutes"]); minutes > 0 {
			b.WriteString(`<span class="meta-dot">·</span><span>`)
			fmt.Fprintf(&b, `%d 分钟`, minutes)
			b.WriteString(`</span>`)
		}
		b.WriteString(`</div></div></a>`)
	} else {
		b.WriteString(`<div class="hero-feature hero-feature--empty">`)
		b.WriteString(`<p>还没有文章。文章会出现在这里。</p></div>`)
	}
	b.WriteString(`</section></div>`)
	return template.HTML(b.String())
}

// renderOwnerLine 渲染 hero 里的身份行：站主名 · 一句话身份 + GitHub / 邮箱小链接。
// bio 为空时整行不渲染（不硬造身份），链接未配置则逐个隐藏。
// bio 必须先 TrimSpace 再判空：前端 Home.vue 的 identityText 就是这么判的，
// 只填了空白的 bio 在壳里会渲染出一行「名字 · 」，正是要避免的噪音。
// name 同样 trim：库里的历史值可能带首尾空白，不 trim 会渲染成「维嘉  · 身份」
// 这种多一个空格的错位，且与前端对 name 做空串兜底再 trim 的口径不一致。
func renderOwnerLine(owner map[string]any, name, bio string) string {
	bio = strings.TrimSpace(bio)
	name = strings.TrimSpace(name)
	// 身份行的成立条件是「有一句话身份」：只有站主名不足以回答「这是谁」，
	// 硬渲染会退化成重复页脚署名的一行噪音。
	if bio == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<div class="hero-identity">`)
	b.WriteString(`<span class="hero-identity-text">`)
	if name != "" {
		b.WriteString(template.HTMLEscapeString(name))
		b.WriteString(` · `)
	}
	b.WriteString(template.HTMLEscapeString(bio))
	b.WriteString(`</span>`)
	if github := stringOf(owner["github"]); github != "" {
		fmt.Fprintf(&b, `<a class="hero-identity-link" href="%s" rel="noopener">GitHub</a>`, template.HTMLEscapeString(github))
	}
	if email := stringOf(owner["email"]); email != "" {
		fmt.Fprintf(&b, `<a class="hero-identity-link" href="mailto:%s">邮箱</a>`, template.HTMLEscapeString(email))
	}
	b.WriteString(`</div>`)
	return b.String()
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

// injectHomeFirstPaint 为首页拼出「hero 骨架 + 引导数据」。首页数据查询或渲染
// 任何一步失败都记日志并返回原文档：首屏直出是增益，不是可用性前提。
func (a *API) injectHomeFirstPaint(c *gin.Context, document string) string {
	payload, err := a.homeData(nil)
	if err != nil {
		log.Printf("首页首屏直出失败，回落原始 index: %v", err)
		return document
	}
	site := asMap(payload["site"])
	home := gin.H{}
	for key, value := range payload {
		if key == "site" {
			continue
		}
		home[key] = value
	}
	boot, err := json.Marshal(gin.H{"site": site, "home": home})
	if err != nil {
		log.Printf("首页引导数据序列化失败，回落原始 index: %v", err)
		return document
	}
	page := injectHomeShell(document, renderHomeShell(payload))
	return injectBootData(page, boot)
}
