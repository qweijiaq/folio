import { describe, expect, it } from 'vitest'
import { citeHref, citeId, citedNumbers, faqAnchor, sourceUrl } from './citations'

describe('引用锚点约定', () => {
  it('第 n 条证据的 id 与正文 [n] 的 href 对得上', () => {
    expect(citeId(1)).toBe('cite-1')
    expect(citeHref(3)).toBe('#cite-3')
    // 正文里 href 的编号就是证据下标 +1
    expect(citeHref(2)).toBe(`#${citeId(2)}`)
  })

  it('FAQ 引用补上条目锚点，其余 kind 保持服务端给的地址', () => {
    expect(sourceUrl({ kind: 'faq', id: 12, url: '/faq' })).toBe('/faq#faq-12')
    expect(sourceUrl({ kind: 'faq', id: 12, url: '' })).toBe('/faq#faq-12')
    expect(sourceUrl({ kind: 'doc', id: 3, url: '/docs/3' })).toBe('/docs/3')
    expect(sourceUrl({ kind: 'article', id: 4, url: '/articles/4' })).toBe('/articles/4')
    expect(sourceUrl({ kind: 'help', url: '/about#editor' })).toBe('/about#editor')
    expect(sourceUrl(null)).toBe('')
    expect(faqAnchor(12)).toBe('faq-12')
  })

  it('从回答正文收集被引用的编号：去重升序，忽略 0 与越界格式', () => {
    expect(citedNumbers('先看 [2]，再看 [1]，重复 [2]，还有 [0] 和 [x]')).toEqual([1, 2])
    expect(citedNumbers('')).toEqual([])
    expect(citedNumbers(null)).toEqual([])
    expect(citedNumbers('[123]')).toEqual([123])
  })
})
