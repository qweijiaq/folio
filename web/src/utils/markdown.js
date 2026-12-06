import MarkdownIt from 'markdown-it'
import hljs from 'highlight.js/lib/core'
import javascript from 'highlight.js/lib/languages/javascript'
import typescript from 'highlight.js/lib/languages/typescript'
import go from 'highlight.js/lib/languages/go'
import python from 'highlight.js/lib/languages/python'
import bash from 'highlight.js/lib/languages/bash'
import json from 'highlight.js/lib/languages/json'
import css from 'highlight.js/lib/languages/css'
import xml from 'highlight.js/lib/languages/xml'
import sql from 'highlight.js/lib/languages/sql'
import yaml from 'highlight.js/lib/languages/yaml'
import markdown from 'highlight.js/lib/languages/markdown'
import ini from 'highlight.js/lib/languages/ini'
import diff from 'highlight.js/lib/languages/diff'
import { applyStamps } from '../data/stamps'

const languages = { javascript, typescript, go, python, bash, json, css, xml, sql, yaml, markdown, ini, diff }
Object.entries(languages).forEach(([name, def]) => hljs.registerLanguage(name, def))
hljs.registerLanguage('js', javascript)
hljs.registerLanguage('ts', typescript)
hljs.registerLanguage('golang', go)
hljs.registerLanguage('shell', bash)
hljs.registerLanguage('html', xml)
hljs.registerLanguage('md', markdown)
hljs.registerLanguage('yml', yaml)

const md = new MarkdownIt({
  html: false,
  linkify: true,
  breaks: false,
  typographer: false
})
md.enable(['table', 'strikethrough'])

md.inline.ruler.before('link', 'wiki_link', (state, silent) => {
  const start = state.pos
  if (state.src.charCodeAt(start) !== 0x5b || state.src.charCodeAt(start + 1) !== 0x5b) return false
  const end = state.src.indexOf(']]', start + 2)
  if (end < 0) return false
  const title = state.src.slice(start + 2, end).trim()
  if (!title || /[\r\n]/.test(title)) return false
  // [[stamp:id]] 是印章彩蛋，不是 wiki 链接：让位给后续的纯文本替换，
  // 否则会被当作缺失的双链包成 wiki-link--missing。
  if (title.startsWith('stamp:')) return false
  if (!silent) {
    const token = state.push('wiki_link', 'a', 0)
    token.content = title
    token.markup = '[['
  }
  state.pos = end + 2
  return true
})

md.renderer.rules.wiki_link = (tokens, idx, options, env) => {
  const title = tokens[idx].content.trim()
  const item = (env?.linkMap || {})[title.toLowerCase()]
  if (!item) {
    return `<span class="wiki-link wiki-link--missing" title="没有找到同名内容">[[${md.utils.escapeHtml(title)}]]</span>`
  }
  const kind = item.kind === 'doc' ? 'docs' : 'articles'
  return `<a class="wiki-link" href="/${kind}/${item.id}">${md.utils.escapeHtml(title)}</a>`
}

// 引用标号 [1]：AI 回答里的资料来源编号。渲染成指向证据列表的锚点，
// 而不是留着一段没人能点的纯文本。
// 位置在 link 规则之前（backticks 之后），代码段内的 [1] 不会被误伤；
// 后面紧跟 ( 或 : 的是普通链接/引用式定义，交还给 link 规则。
md.inline.ruler.before('link', 'citation', (state, silent) => {
  const start = state.pos
  if (state.src.charCodeAt(start) !== 0x5b) return false
  const end = state.src.indexOf(']', start + 1)
  if (end < 0) return false
  const inner = state.src.slice(start + 1, end)
  if (!/^\d{1,3}$/.test(inner)) return false
  const next = state.src.charCodeAt(end + 1)
  // ( = 普通链接，: = 引用式链接定义，都让位。
  if (next === 0x28 || next === 0x3a) return false
  // 已有的引用式定义（[1]: url）优先：让 reference 规则把它解析成链接。
  const references = state.env?.references
  if (references && references[inner]) return false
  // 链接文字里的 [1] 不能再渲成 <a>（<a> 套 <a> 是非法嵌套）。
  if (state.linkLevel > 0) return false
  if (!silent) {
    const prefix = state.env?.citePrefix || 'cite-'
    const token = state.push('citation', 'a', 0)
    token.content = inner
    token.meta = { href: `#${prefix}${inner}` }
  }
  state.pos = end + 1
  return true
})

md.renderer.rules.citation = (tokens, idx) => {
  const n = tokens[idx].content
  const href = tokens[idx].meta?.href || `#cite-${n}`
  return `<a href="${md.utils.escapeHtml(href)}" class="cite" title="查看第 ${n} 条引用资料">[${n}]</a>`
}

md.renderer.rules.fence = (tokens, idx, options, env, self) => {
  const token = tokens[idx]
  const info = (token.info || '').trim()
  // 只对显式的 html-book 围栏放行原始 HTML；其他内容仍按 html:false 转义。
  // 这个围栏只应该出现在受信任的编辑内容里（图解书导出）。
  if (info === 'html-book') return token.content
  // run:js 代码块渲染为可运行沙箱的挂载点（由 MarkdownView 在渲染后挂载 CodeRunner）。
  // data-code 用 encodeURIComponent 编码，避免 HTML 属性注入。
  const runMatch = /^run:([a-z0-9]+)/i.exec(info)
  if (runMatch) {
    const lang = runMatch[1].toLowerCase()
    const encoded = encodeURIComponent(token.content)
    return `<div class="code-runner-mount" data-run-lang="${md.utils.escapeHtml(lang)}" data-code="${encoded}"></div>`
  }
  const lang = info.split(/\s+/)[0] || ''
  let body
  if (lang && hljs.getLanguage(lang)) {
    body = hljs.highlight(token.content, { language: lang, ignoreIllegals: true }).value
  } else {
    body = md.utils.escapeHtml(token.content)
  }
  const label = lang ? md.utils.escapeHtml(lang) : 'text'
  return `<div class="code-block"><div class="code-head"><span class="code-lang">${label}</span><span class="code-actions"><button class="code-explain" type="button" aria-label="AI 讲解这段代码" title="AI 讲解">讲解</button><button class="code-toggle" type="button" aria-expanded="true">收起</button><button class="code-copy" type="button">复制</button></span></div><pre class="hljs"><code class="language-${label}">${body}</code></pre></div>`
}

md.renderer.rules.link_open = (tokens, idx, options, env, self) => {
  const href = tokens[idx].attrGet('href') || ''
  if (/^https?:\/\//i.test(href)) {
    tokens[idx].attrSet('target', '_blank')
    tokens[idx].attrSet('rel', 'noopener noreferrer')
  }
  return self.renderToken(tokens, idx, options)
}

export function renderMarkdown(source, linkMap = {}) {
  let html = md.render(source || '', { linkMap })
  // 给单独成段的图片和图注加上类名，方便统一居中
  html = html.replace(/<p>\s*(<img[^>]*>)\s*<\/p>/g, '<p class="md-image">$1</p>')
  html = html.replace(
    /<p>\s*<em>(图\s*\d+[：:][\s\S]*?)<\/em>\s*<\/p>/g,
    '<p class="md-caption"><em>$1</em></p>'
  )
  const toc = []
  html = html.replace(/<h([1-4])>(.*?)<\/h\1>/g, (match, level, inner) => {
    const id = `h-${toc.length + 1}`
    const text = inner.replace(/<[^>]+>/g, '')
    toc.push({ level: Number(level), text, id })
    return `<h${level} id="${id}">${inner}<a class="heading-anchor" href="#${id}" aria-label="复制本节链接" title="复制本节链接">#</a></h${level}>`
  })
  html = html.replace(/<img /g, '<img loading="lazy" tabindex="0" ')
  // 手绘印章：正文里的 [[stamp:id]] 在渲染后变成可点按钮；未知 id 原样保留。
  // 放在最后一步，避免标记被 wiki_link/link 规则先行吞掉或转义。
  const stamped = applyStamps(html)
  return { html: stamped.html, toc }
}
