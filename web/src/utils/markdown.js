import { typesetBibliography } from './readingGuide'
import { parseFigure } from './readingFigures'
import { addSections, wikiLink } from './markdownSections'
import { codeLines } from './codeLines'
import { markdownExtensions } from './markdownExtensions'
import { tex } from '@mdit/plugin-tex'
import { installHtml } from './markdownHtml'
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
  html: true,
  linkify: true,
  breaks: false,
  typographer: false
})
md.enable(['table', 'strikethrough'])
const cleanHtml = installHtml(md)
md.use(markdownExtensions)
function formula(source, display, attrs = '') {
  const tag = display ? 'div' : 'span'
  return `<${tag} class="folio-math"${attrs}>${md.utils.escapeHtml(source.trim())}</${tag}>`
}
md.use(tex, { delimiters: 'all', render: (source, display) => formula(source, display) })
md.renderer.rules.math_block = (tokens, i, options, env, self) =>
  formula(tokens[i].content, true, self.renderAttrs(tokens[i]))

md.inline.ruler.before('link', 'wiki_link', (state, silent) => {
  const start = state.pos
  if (state.src.charCodeAt(start) !== 0x5b || state.src.charCodeAt(start + 1) !== 0x5b) return false
  const end = state.src.indexOf(']]', start + 2)
  if (end < 0) return false
  const title = state.src.slice(start + 2, end).trim()
  if (!title || /[\r\n]/.test(title)) return false
  // 旧文章的装饰标记不再显示，未知标记和代码示例保持原文。
  if (/^stamp:(first-commit|paper-ink|one-person)$/.test(title)) {
    state.pos = end + 2
    return true
  }
  if (title.startsWith('stamp:')) return false
  if (!silent) {
    const token = state.push('wiki_link', 'a', 0)
    token.content = title
    token.markup = '[['
  }
  state.pos = end + 2
  return true
})

md.renderer.rules.wiki_link = (tokens, idx, options, env) =>
  wikiLink(tokens[idx].content, env.linkMap, md.utils.escapeHtml)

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
  if (!state.env?.citationCount || Number(inner) < 1 || Number(inner) > state.env.citationCount) return false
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
    token.meta = { href: `#${prefix}${Number(inner)}` }
  }
  state.pos = end + 1
  return true
})

md.renderer.rules.citation = (tokens, idx) => {
  const n = tokens[idx].content
  const href = tokens[idx].meta?.href || `#cite-${n}`
  return `<a href="${md.utils.escapeHtml(href)}" class="cite" title="查看第 ${n} 条引用资料">[${n}]</a>`
}

const SUPPORTED_ANNOTATION_CLOSES = new Set([
  'paragraph_close',
  'heading_close',
  'bullet_list_close',
  'ordered_list_close',
  'blockquote_close',
  'table_close'
])

// findPreviousBlockToken 从 index 往前寻找紧邻的顶层块起始 token（自闭合块或与 *_close 配对的 *_open）。
function findPreviousBlockToken(tokens, index) {
  for (let j = index - 1; j >= 0; j--) {
    const t = tokens[j]
    if (t.hidden) continue
    if (t.level === 0 && (t.type === 'fence' || t.type === 'code_block' || t.type === 'math_block')) {
      return t
    }
    if (t.level === 0 && SUPPORTED_ANNOTATION_CLOSES.has(t.type)) {
      const openType = t.type.replace(/_close$/, '_open')
      for (let k = j; k >= 0; k--) {
        if (tokens[k].level === 0 && tokens[k].type === openType) {
          return tokens[k]
        }
      }
      return null
    }
    if (t.level === 0) return null
  }
  return null
}

// 作者页边批注：^^[批注文字] 作为独立段落紧跟在被批注块之后时，
// 在 token 层精确把 data-annotated="note-N" 挂到紧邻的前一个顶层块上，
// 避免 HTML 正则跨段落误匹配到前面的图片。
md.core.ruler.after('inline', 'author_annotations', (state) => {
  const annotations = state.env?.annotations
  if (!Array.isArray(annotations)) return
  const tokens = state.tokens
  for (let i = 0; i <= tokens.length - 3; i++) {
    const open = tokens[i]
    const inline = tokens[i + 1]
    const close = tokens[i + 2]
    if (
      open.type !== 'paragraph_open' ||
      open.level !== 0 ||
      inline.type !== 'inline' ||
      close.type !== 'paragraph_close'
    ) {
      continue
    }
    const match = inline.content.trim().match(/^\^\^\[([\s\S]+)\](?:\^\^)?$/)
    if (!match) continue
    const text = match[1].trim().replace(/`([^`\n]+)`/g, '$1')
    if (!text) continue
    const target = findPreviousBlockToken(tokens, i)
    if (!target) continue
    const id = `note-${annotations.length + 1}`
    target.attrSet('data-annotated', id)
    annotations.push({ id, text })
    if (state.env.articleNotes) {
      const marker = new state.Token('annotation_ref', 'button', 0)
      marker.meta = { id, number: annotations.length }
      tokens.splice(i, 3, marker)
    } else {
      tokens.splice(i, 3)
      i--
    }
  }
})

md.renderer.rules.annotation_ref = (tokens, i, options, env) => {
  const { id, number } = tokens[i].meta
  return `<button type="button" class="annotation-ref" id="${env.docId}-${id}" aria-expanded="false" data-note="${number}">批注 ${String(number).padStart(2, '0')}</button>`
}

md.renderer.rules.fence = (tokens, idx, options, env, self) => {
  const token = tokens[idx]
  const info = (token.info || '').trim()
  if (info === 'html-book') return cleanHtml(token.content)
  const title = info.match(/(?:^|\s)title=(?:"([^"]*)"|'([^']*)')/)
  const meta = title ? info.replace(title[0], ' ').trim() : info
  const filename = (title?.[1] || title?.[2] || '').trim()
  const ranges = meta.match(/(?:^|\s)\{(\d+(?:-\d+)?(?:,\s*\d+(?:-\d+)?)*)\}(?=\s|$)/)?.[1]
  // 粘贴可能带入零宽字符。图表、公式和代码标签共用语言识别，原稿与块内容保持不变。
  const language = meta.replace(/[\u200b-\u200f\u2060\ufeff]/g, '').trim()
  const figure = parseFigure(language, token.content, filename)
  if (figure) {
    const index = env.figures.push(figure) - 1
    return `<div class="md-stage" data-figure="${index}"${self.renderAttrs(token)}></div>`
  }
  const lang = language.replace(/^run:/i, '').match(/^[\w+#.-]+/)?.[0] || ''
  const richLang = /^run:/i.test(language) ? '' : lang
  if (/^(math|latex|tex)$/i.test(richLang)) return formula(token.content, true, self.renderAttrs(token))
  if (/^mermaid$/i.test(richLang)) {
    return `<figure class="folio-diagram"${self.renderAttrs(token)}><pre>${md.utils.escapeHtml(token.content.trim())}</pre></figure>`
  }
  let body
  if (lang && hljs.getLanguage(lang)) {
    body = hljs.highlight(token.content, { language: lang, ignoreIllegals: true }).value
  } else {
    body = md.utils.escapeHtml(token.content)
  }
  body = codeLines(body, ranges)
  const escapedName = md.utils.escapeHtml(filename)
  const file = filename ? `<span class="code-filename" tabindex="0" title="${escapedName}">${escapedName}</span>` : ''
  const label = lang ? md.utils.escapeHtml(lang) : 'text'
  // 成段的自然语言按示例排版，带列对齐、缩进或行号的文本继续使用等宽字体。
  const proseExample = env.articleNotes && /^(?:text|txt|plaintext)$/i.test(lang) && !filename && !ranges &&
    !/(?:^ +|\t| {2,}|[│├└─┌┐┘┬┴]|^[$#>\[]|^\w+:\/\/|^(?:Status|Page|Metric|Running|Loaded|Starting)\b)/m.test(token.content) &&
    /(?:[A-Za-z]{2,} [A-Za-z]{2,}|\p{Script=Han}{3})/u.test(token.content)
  const display = env.articleNotes && /^(?:text|plaintext|txt)$/i.test(label) ? '文本' : label
  const annotated = token.attrGet('data-annotated')
  const annotatedAttr = annotated ? ` data-annotated="${md.utils.escapeHtml(annotated)}"` : ''
  return `<div class="code-block"${annotatedAttr}${proseExample ? ' data-prose-example' : ''}><div class="code-head"><span class="code-lang">${display}</span>${file}<span class="code-actions"><button class="code-toggle" type="button" aria-expanded="true">收起</button><button class="code-copy" type="button">复制</button></span></div><pre class="hljs"><code class="language-${label}">${body}</code></pre></div>`
}

md.renderer.rules.link_open = (tokens, idx, options, env, self) => {
  const href = tokens[idx].attrGet('href') || ''
  if (/^https?:\/\//i.test(href)) {
    tokens[idx].attrSet('target', '_blank')
    tokens[idx].attrSet('rel', 'noopener noreferrer')
  }
  return self.renderToken(tokens, idx, options)
}

// renderMarkdown 渲染 Markdown 并生成目录、批注与图片增强。
export function renderMarkdown(source, linkMap = {}, instance = 'main', { articleNotes = false, bibliography = false, citationCount = 0, citePrefix = 'cite-' } = {}) {
  const figures = []
  const annotations = []
  const docId = instance.replace(/[^a-zA-Z0-9_-]/g, '')
  let html = md.render(source || '', { linkMap, figures, annotations, docId, articleNotes, citationCount, citePrefix })
  // 给单独成段的图片和图注加上类名，方便统一居中（保留可能已注入的 data-annotated）
  html = html.replace(/<p((?: [^>]*)?)>\s*(<img[^>]*>)\s*<\/p>/g, '<p$1 class="md-image">$2</p>')
  html = html.replace(
    /<p>\s*<em>(图\s*\d+[：:][\s\S]*?)<\/em>\s*<\/p>/g,
    '<p class="md-caption"><em>$1</em></p>'
  )
  if (bibliography) html = typesetBibliography(html)
  const toc = []
  html = addSections(html, toc, md.utils, articleNotes)
  html = html.replace(/<img /g, '<img loading="lazy" tabindex="0" ')
  return { html, toc, annotations, figures }
}
