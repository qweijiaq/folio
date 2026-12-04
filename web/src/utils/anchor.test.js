import { describe, expect, it } from 'vitest'
import { anchorOf, hashSeedHex, quoteOf } from './anchor.js'

// 极简 DOM 假体：只提供 anchorOf 需要的接口。
function fakeEl({ tagName = 'P', id = '', parent = null, text = '', closestMatch = null } = {}) {
  const el = {
    tagName,
    id,
    parentElement: parent,
    textContent: text,
    closest(sel) {
      if (closestMatch) return closestMatch
      return null
    }
  }
  return el
}

describe('hashSeedHex', () => {
  it('同文本同哈希，改一字不同', () => {
    expect(hashSeedHex('缓存')).toBe(hashSeedHex('缓存'))
    expect(hashSeedHex('缓存')).not.toBe(hashSeedHex('缓存2'))
  })
})

describe('anchorOf', () => {
  it('优先返回最近 heading 的 id', () => {
    const heading = fakeEl({ tagName: 'H2', id: 'h-3' })
    const p = fakeEl({ tagName: 'P', parent: heading })
    const selection = { isCollapsed: false, anchorNode: p, toString: () => '文字' }
    expect(anchorOf(selection, {})).toBe('h-3')
  })

  it('无 heading 时用段落文本哈希（p- 前缀）', () => {
    const p = fakeEl({ tagName: 'P', text: '  这是一段被评论的文字  ', closestMatch: null })
    p.closest = () => p
    const selection = { isCollapsed: false, anchorNode: p, toString: () => '这是一段' }
    const anchor = anchorOf(selection, {})
    expect(anchor.startsWith('p-')).toBe(true)
    // 同段落再取一次稳定
    expect(anchorOf(selection, {})).toBe(anchor)
  })

  it('折叠选区返回空', () => {
    expect(anchorOf({ isCollapsed: true }, {})).toBe('')
    expect(anchorOf(null, {})).toBe('')
  })
})

describe('quoteOf', () => {
  it('trim 并截断到 200 字', () => {
    expect(quoteOf('  hi  ')).toBe('hi')
    expect(Array.from(quoteOf('字'.repeat(300))).length).toBe(200)
  })
})
