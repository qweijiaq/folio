// 段落评论的渲染侧纯逻辑：把服务端返回的 anchor 分组对到正文 DOM 上。
//
// 服务端 anchor 的生成规则（utils/anchor.js anchorOf）：
// 1. 选区落在某个带 id 的 h1-h4 段落里 → 该 heading id（如 h-3，整节共享）；
// 2. 否则取选区所在段落文本前 60 字的哈希 → p-<hex>。
// 这里用同一套规则反算每个块级元素的 anchor，才能给已有评论的段落加高亮。

import { hashSeedHex } from './anchor'

export const PARAGRAPH_SELECTOR = 'p, li, blockquote, td'
export const HEADING_SELECTOR = 'h1, h2, h3, h4'

export function paragraphAnchor(text) {
  const normalized = String(text || '').trim().slice(0, 60)
  return normalized ? `p-${hashSeedHex(normalized)}` : ''
}

// 单个元素的 anchor：最近 heading 优先，否则段落文本哈希。
export function resolveAnchor(headingId, text) {
  if (headingId) return headingId
  return paragraphAnchor(text)
}

export function anchorKeys(state) {
  const list = state?.anchors
  if (!Array.isArray(list)) return []
  return list.map((group) => String(group?.anchor || '')).filter(Boolean)
}

// 段落分组里评论总数（用于「段落评论 N 条」这类展示）。
export function anchorCommentCount(state) {
  const list = state?.anchors
  if (!Array.isArray(list)) return 0
  return list.reduce((sum, group) => sum + (Array.isArray(group?.comments) ? group.comments.length : 0), 0)
}

function nearestHeadingId(node, root) {
  let cursor = node.parentElement
  while (cursor && cursor !== root) {
    if (/^H[1-4]$/.test(cursor.tagName || '') && cursor.id) return cursor.id
    cursor = cursor.parentElement
  }
  return ''
}

// 在正文容器里给命中 anchor 的段落/标题打标，返回命中数量。
// 每次调用先清掉旧标记，避免换文章/删光评论后残留高亮。
export function markCommentAnchors(root, keys) {
  if (!root || typeof root.querySelectorAll !== 'function') return 0
  const wanted = new Set(Array.isArray(keys) ? keys : [])
  const nodes = [...root.querySelectorAll(PARAGRAPH_SELECTOR), ...root.querySelectorAll(HEADING_SELECTOR)]
  for (const node of nodes) {
    node.classList.remove('has-comments')
    node.removeAttribute('data-comment-anchor')
  }
  if (!wanted.size) return 0
  let count = 0
  for (const node of root.querySelectorAll(PARAGRAPH_SELECTOR)) {
    const anchor = resolveAnchor(nearestHeadingId(node, root), node.textContent || '')
    if (!anchor || !wanted.has(anchor)) continue
    node.classList.add('has-comments')
    node.setAttribute('data-comment-anchor', anchor)
    count += 1
  }
  // 整节评论（anchor 是 heading id）落在标题上，读者才知道「这一节有讨论」。
  for (const heading of root.querySelectorAll(HEADING_SELECTOR)) {
    if (!heading.id || !wanted.has(heading.id)) continue
    heading.classList.add('has-comments')
    heading.setAttribute('data-comment-anchor', heading.id)
    count += 1
  }
  return count
}
