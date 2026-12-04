// 段落锚点的前端纯逻辑：给选区文本生成稳定 anchor。
// 优先用最近的 heading id（markdown-it 渲染出的 h-N）；否则用段落原文前 60 字的哈希。
// 同一段文字永远同 anchor，改一个字就变——这是段落评论可分组的前提。

export function hashSeedHex(text) {
  let h = 2166136261
  const value = String(text || '')
  for (let i = 0; i < value.length; i += 1) {
    h ^= value.charCodeAt(i)
    h = Math.imul(h, 16777619)
  }
  return (h >>> 0).toString(16)
}

// 从 DOM 选区推断 anchor：向上找最近的带 id 的 h1-h4 标题；找不到就用选区所在段落文本哈希。
export function anchorOf(selection, container) {
  if (!selection || selection.isCollapsed) return ''
  let node = selection.anchorNode
  // 文本节点取父元素。
  let el = node && node.nodeType === 3 ? node.parentElement : node
  const root = container || (el && el.closest('.prose')) || document
  // 优先最近的 heading。
  let heading = null
  let cursor = el
  while (cursor && cursor !== root) {
    if (/^H[1-4]$/.test(cursor.tagName || '') && cursor.id) {
      heading = cursor
      break
    }
    cursor = cursor.parentElement
  }
  if (heading) return heading.id
  // 否则用段落原文哈希。
  const paragraph = el && el.closest('p, li, blockquote, td')
  const text = (paragraph ? paragraph.textContent : selection.toString()) || ''
  const normalized = text.trim().slice(0, 60)
  return normalized ? `p-${hashSeedHex(normalized)}` : ''
}

// 选区引用文字（≤200 字，去首尾空白）。
export function quoteOf(selection) {
  const text = String(selection || '').trim()
  return Array.from(text).slice(0, 200).join('')
}
