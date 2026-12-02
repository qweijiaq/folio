// Publish 视图共享纯函数：逐字搬移自原 Publish.vue（行为不变）。
// 包含 frontmatter/标题解析、图片相对路径检测与替换、标签解析、审校建议应用。

export function sameTitle(a, b) {
  return String(a || '').trim().toLowerCase() === String(b || '').trim().toLowerCase()
}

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

export function extractFrontmatter(text) {
  const match = String(text || '').match(/^---\r?\n([\s\S]*?)\r?\n---\r?\n?/)
  if (!match) return { title: '', content: text }
  const titleMatch = match[1].match(/^title:\s*["']?(.*?)["']?\s*$/m)
  return {
    title: titleMatch?.[1]?.trim() || '',
    content: String(text).slice(match[0].length)
  }
}

export function guessTitle(text, fallback) {
  const front = extractFrontmatter(text).title
  if (front) return front
  const heading = String(text || '').match(/^#\s+(.+)$/m)
  return heading?.[1]?.trim() || fallback || ''
}

export const isAbsoluteImage = (ref) => {
  const value = String(ref || '').trim().replace(/^<|>$/g, '')
  return !value || value.startsWith('#') || /^(https?:)?\/\//i.test(value) || value.startsWith('/') || value.startsWith('data:')
}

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
  const resolve = (raw) => {
    const norm = normalizeImageRef(raw)
    if (!norm) return null
    if (byPath.has(norm)) return byPath.get(norm)
    const base = norm.split('/').pop()
    return byBase.get(base) || byBase.get(base.toLowerCase()) || null
  }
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

export function applyEdits(text, list) {
  let output = text
  for (const edit of list) {
    if (!edit.find || !output.includes(edit.find)) continue
    output = output.replace(edit.find, edit.replace)
  }
  return output
}
