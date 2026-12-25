import { linkPath } from './iconPaths'

const linkIcon = '<svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">' + linkPath + '</svg>'

// 标题和双链共用同一个片段算法，不依赖目录序号。
export function sectionId(text) {
  const normalized = text.normalize('NFKC').trim().toLowerCase()
  const slug = normalized.replace(/[^\p{L}\p{N}\p{M}]+/gu, '-').replace(/^-|-$/g, '')
  return 'sec-' + (slug || Array.from(normalized, c => c.codePointAt(0).toString(16)).join('-') || 'section')
}

export function addSections(html, toc, utils, article = false) {
  const used = new Set()
  const counts = new Map()
  return html.replace(/<h([1-4])((?: [^>]*)?)>(.*?)<\/h\1>/g, (match, level, attrs, inner) => {
    const text = utils.unescapeAll(inner.replace(/<sup class="footnote-ref">.*?<\/sup>/g, '').replace(/<[^>]+>/g, '')).trim()
    const base = sectionId(text)
    let count = counts.get(base) || 0
    let id
    do {
      count++
      id = count === 1 ? base : base + '-' + count
    } while (used.has(id))
    counts.set(base, count)
    used.add(id)
    toc.push({ level: Number(level), text, id })
    // 旧链接只有编号，保留同一位置的入口，不污染新目录。
    const legacy = `<span id="h-${toc.length}" class="legacy-heading" aria-hidden="true"></span>`
    const label = article ? inner.replace(/^((?:第\s*\d+\s*章|\d+(?:\.\d+){1,4}))(?=\s)/u, '<span class="section-number">$1</span>') : inner
    return `<h${level}${attrs} id="${id}">${legacy}${label}<a class="heading-anchor" href="#${id}" aria-label="复制本节链接" title="复制本节链接">${article ? linkIcon : '#'}</a></h${level}>`
  })
}

export function wikiLink(raw, index, escape) {
  const bar = raw.indexOf('|')
  const path = (bar < 0 ? raw : raw.slice(0, bar)).trim()
  const alias = bar < 0 ? '' : raw.slice(bar + 1).trim()
  const hash = path.indexOf('#')
  const split = hash > 0 && hash < path.length - 1
  const title = (split ? path.slice(0, hash) : path).trim().toLowerCase()
  const section = split ? path.slice(hash + 1).trim() : ''
  const item = Object.hasOwn(index, title) && index[title]
  if (!item) return `<span class="wiki-link wiki-link--missing" title="没有找到同名内容 [[${escape(raw)}]]">${escape(alias || path)}</span>`
  const kind = item.kind === 'doc' ? 'docs' : 'articles'
  const fragment = section ? '#' + sectionId(section) : ''
  return `<a class="wiki-link" href="/${kind}/${Number(item.id)}${fragment}">${escape(alias || path)}</a>`
}
