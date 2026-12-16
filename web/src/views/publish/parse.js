
export function sameTitle(a, b) {
  return String(a || '').trim().toLowerCase() === String(b || '').trim().toLowerCase()
}

// parseTags 解析标签输入并清理空项。
export function parseTags(value) {
  const seen = new Set()
  const items = []
  for (const part of String(value || '').split(/[、,，;；\s]+/)) {
    const tag = part.trim().replace(/^#+/, '').slice(0, 16)
    if (!tag) continue
    const key = tag.toLowerCase()
    if (seen.has(key)) continue
    seen.add(key)
    items.push(tag)
    if (items.length >= 6) break
  }
  return items
}

// stripBOM 去掉 UTF-8 BOM：Windows / 部分编辑器导出的 .md 会带 \uFEFF，
// 不去掉时首行的 `---` 被当成 "\uFEFF---"，frontmatter 解析失败、`---` 直接进正文。
export function stripBOM(text) {
  return String(text || '').replace(/^\uFEFF/, '')
}

// splitFrontmatterValue 拆 frontmatter 里的数组/标量：
//   tags: [a, b]        → ['a','b']
//   tags: a, b          → ['a','b']
//   tags:\n  - a\n  - b → ['a','b']
//   title: "x"          → 'x'
function splitFrontmatterValue(raw) {
  const value = String(raw || '').trim()
  if (!value) return ''
  if (value.startsWith('[') && value.endsWith(']')) {
    return value
      .slice(1, -1)
      .split(',')
      .map((part) => part.trim().replace(/^["']|["']$/g, ''))
      .filter(Boolean)
  }
  return value.replace(/^["']|["']$/g, '')
}

// parseFrontmatterBlock 解析 Markdown frontmatter 字段。
function parseFrontmatterBlock(block) {
  const lines = block.split(/\r?\n/)
  const meta = {}
  for (let i = 0; i < lines.length; i += 1) {
    const line = lines[i]
    const kv = line.match(/^([A-Za-z0-9_-]+):\s*(.*)$/)
    if (!kv) continue
    const key = kv[1].toLowerCase()
    const rest = kv[2]
    // 块状数组：key: 换行 + 若干 "  - item"。
    if (!rest.trim()) {
      const items = []
      let j = i + 1
      while (j < lines.length) {
        const item = lines[j].match(/^\s*-\s+(.*)$/)
        if (!item) break
        const cleaned = splitFrontmatterValue(item[1])
        if (cleaned) items.push(cleaned)
        j += 1
      }
      if (items.length) {
        meta[key] = items
        i = j - 1
        continue
      }
    }
    meta[key] = splitFrontmatterValue(rest)
  }
  return meta
}

// extractFrontmatter 拆分 frontmatter 与正文。
export function extractFrontmatter(text) {
  const source = stripBOM(text)
  const match = source.match(/^---\r?\n([\s\S]*?)\r?\n---\r?\n?/)
  if (!match) return { title: '', content: source, tags: [], summary: '', date: '' }
  const meta = parseFrontmatterBlock(match[1])
  // asList 将 frontmatter 字段规范化为字符串列表。
  const asList = (value) => {
    if (Array.isArray(value)) return value
    // Hexo/Obsidian 常见写法是 "tags: go, 笔记"，标量也要按逗号/顿号拆开。
    if (typeof value === 'string' && value) {
      return value.split(/[,，、;；]/).map((part) => part.trim()).filter(Boolean)
    }
    return []
  }
  const tags = asList(meta.tags)
    .slice(0, 6)
    .map((t) => String(t).replace(/^#+/, '').trim())
    .filter(Boolean)
  return {
    title: String(meta.title || '').trim(),
    tags,
    summary: String(meta.summary || meta.description || meta.abstract || '').trim(),
    date: String(meta.date || '').trim(),
    content: source.slice(match[0].length)
  }
}

// guessTitle 从正文首个标题推断文章标题。
export function guessTitle(text, fallback) {
  const front = extractFrontmatter(text).title
  if (front) return front
  const heading = String(text || '').match(/^#\s+(.+)$/m)
  return heading?.[1]?.trim() || fallback || ''
}

// isAbsoluteImage 判断图片引用是否为绝对地址或内联数据。
export const isAbsoluteImage = (ref) => {
  const value = String(ref || '').trim().replace(/^<|>$/g, '')
  return !value || value.startsWith('#') || /^(https?:)?\/\//i.test(value) || value.startsWith('/') || value.startsWith('data:')
}

// hasRelativeImage 判断正文是否引用了相对路径图片。
export const hasRelativeImage = (markdown) => {
  const text = String(markdown || '')
  const inline = /!\[[^\]]*\]\(\s*(<[^>]+>|[^)\s]+)|<img\b[^>]*\bsrc=["']([^"']+)["']/gi
  let match
  while ((match = inline.exec(text))) {
    if (!isAbsoluteImage(match[1] || match[2] || '')) return true
  }
  const definitions = /^\s*\[[^\]]+\]:\s*(<[^>]+>|\S+)/gm
  while ((match = definitions.exec(text))) {
    if (!isAbsoluteImage(match[1])) return true
  }
  return false
}

// normalizeImageRef 规范化相对图片路径。
export function normalizeImageRef(value) {
  let ref = String(value || '').trim().replace(/^<|>$/g, '')
  ref = ref.split(/[?#]/)[0].replace(/\\/g, '/')
  try {
    ref = decodeURIComponent(ref)
  } catch {
    /* keep original */
  }
  return ref.replace(/^(?:\.\.?\/)+/, '').replace(/^\/+/, '')
}

// replaceImagePaths 将正文中的图片路径替换为上传后的地址。
export function replaceImagePaths(text, map) {
  const byPath = new Map()
  const byBase = new Map()
  for (const [name, url] of Object.entries(map)) {
    const norm = normalizeImageRef(name)
    if (!norm) continue
    byPath.set(norm, url)
    const base = norm.split('/').pop()
    if (base) {
      if (!byBase.has(base)) byBase.set(base, url)
      const lower = base.toLowerCase()
      if (!byBase.has(lower)) byBase.set(lower, url)
    }
  }
  // resolve 解析相对路径引用的目标路径。
  const resolve = (raw) => {
    const norm = normalizeImageRef(raw)
    if (!norm) return null
    if (byPath.has(norm)) return byPath.get(norm)
    const base = norm.split('/').pop()
    return byBase.get(base) || byBase.get(base.toLowerCase()) || null
  }
  // replaceDest 替换 Markdown 链接或图片的目标地址。
  const replaceDest = (raw, prefix, suffix) => {
    const url = resolve(raw)
    return url ? `${prefix}${url}${suffix}` : `${prefix}${raw}${suffix}`
  }
  let output = String(text || '')
  // Markdown 图片 / 链接：![alt](images/a.png "title")
  output = output.replace(
    /(!?\[[^\]]*\]\(\s*)(<[^>]+>|[^)\s]+)((?:\s+["'][^"']*["'])?\s*\))/g,
    (_, prefix, dest, suffix) => replaceDest(dest, prefix, suffix)
  )
  // HTML <img src="...">
  output = output.replace(
    /(<img\b[^>]*?\bsrc=["'])([^"']+)(["'])/gi,
    (_, prefix, dest, suffix) => replaceDest(dest, prefix, suffix)
  )
  // 引用式图片：[id]: images/a.png
  output = output.replace(
    /^(\s*\[[^\]]+\]:\s*)(\S+)(.*)$/gm,
    (_, prefix, dest, suffix) => replaceDest(dest, prefix, suffix)
  )
  return output
}
