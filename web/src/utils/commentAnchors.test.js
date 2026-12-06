import { describe, expect, it } from 'vitest'
import {
  PARAGRAPH_SELECTOR,
  HEADING_SELECTOR,
  paragraphAnchor,
  resolveAnchor,
  anchorKeys,
  anchorCommentCount,
  markCommentAnchors
} from './commentAnchors'
import { anchorOf, hashSeedHex } from './anchor'

// 段落锚点必须与「选中文字时生成的 anchor」同口径，否则评论永远对不上正文段落。
// 这里用 anchorOf 的真实逻辑反推：给同一段文本算 anchor，再验证 paragraphAnchor 得到同一个值。
describe('commentAnchors 与服务端/选区 anchor 口径一致', () => {
  it('段落 anchor 与 hashSeedHex 前 60 字同源', () => {
    const text = '这是一段用于验证段落锚点的正文，长度足够超过六十个字符吗？其实不需要。'
    expect(paragraphAnchor(text)).toBe(`p-${hashSeedHex(text.trim().slice(0, 60))}`)
  })

  it('超过 60 字时只看前 60 字（与 anchorOf 一致）', () => {
    const head = 'a'.repeat(60)
    expect(paragraphAnchor(head + '后半段内容不应影响结果')).toBe(paragraphAnchor(head))
  })

  it('空文本不产生 anchor', () => {
    expect(paragraphAnchor('   ')).toBe('')
  })

  it('标题优先于段落文本', () => {
    expect(resolveAnchor('h-3', '任意段落')).toBe('h-3')
    expect(resolveAnchor('', '段落')).toBe(paragraphAnchor('段落'))
  })

  it('anchorKeys 过滤空值并保持顺序', () => {
    expect(anchorKeys({ anchors: [{ anchor: 'h-1' }, { anchor: '' }, { anchor: 'p-abc' }, {}] })).toEqual(['h-1', 'p-abc'])
    expect(anchorKeys(null)).toEqual([])
  })

  it('anchorCommentCount 汇总各分组的评论数', () => {
    expect(
      anchorCommentCount({ anchors: [{ comments: [1, 2] }, { comments: [3] }, { comments: [] }, {}] })
    ).toBe(3)
    expect(anchorCommentCount(undefined)).toBe(0)
  })
})

// markCommentAnchors 依赖 DOM；vitest 默认 node 环境没有 document，
// 这里用一个最小 DOM 替身验证「打标 / 清标」逻辑，避免引入 jsdom 依赖。
function fakeDOM(tree) {
  const nodes = []
  const make = (tag, text, attrs = {}) => {
    const el = {
      tagName: tag.toUpperCase(),
      textContent: text,
      id: attrs.id || '',
      classList: {
        set: new Set(),
        add(c) {
          this.set.add(c)
        },
        remove(c) {
          this.set.delete(c)
        },
        contains(c) {
          return this.set.has(c)
        }
      },
      attrs: {},
      parentElement: null,
      setAttribute(k, v) {
        this.attrs[k] = v
      },
      removeAttribute(k) {
        delete this.attrs[k]
      }
    }
    if (tag.startsWith('p')) nodes.push(el)
    if (/^h[1-4]$/i.test(tag)) nodes.push(el)
    return el
  }
  const root = {
    querySelectorAll(sel) {
      if (sel === PARAGRAPH_SELECTOR) return nodes.filter((n) => n.tagName === 'P')
      if (sel === HEADING_SELECTOR) return nodes.filter((n) => /^H[1-4]$/.test(n.tagName))
      return []
    }
  }
  const built = tree.map(({ tag, text, id }) => make(tag, text, { id }))
  for (const el of built) el.parentElement = root
  return { root, built }
}

describe('markCommentAnchors 给命中段落打标并清理旧标记', () => {
  it('命中段落与标题都加 has-comments', () => {
    const pText = '一段有讨论的正文'
    const { root, built } = fakeDOM([
      { tag: 'h2', text: '小节', id: 'h-2' },
      { tag: 'p', text: pText },
      { tag: 'p', text: '没有讨论的段落' }
    ])
    const keys = [paragraphAnchor(pText), 'h-2']
    const count = markCommentAnchors(root, keys)
    expect(count).toBe(2)
    expect(built[0].classList.contains('has-comments')).toBe(true)
    expect(built[1].classList.contains('has-comments')).toBe(true)
    expect(built[2].classList.contains('has-comments')).toBe(false)
  })

  it('再次调用会清掉不在新列表里的旧标记', () => {
    const pText = '旧讨论段落'
    const { root, built } = fakeDOM([{ tag: 'p', text: pText }])
    markCommentAnchors(root, [paragraphAnchor(pText)])
    expect(built[0].classList.contains('has-comments')).toBe(true)
    markCommentAnchors(root, [])
    expect(built[0].classList.contains('has-comments')).toBe(false)
  })
})
