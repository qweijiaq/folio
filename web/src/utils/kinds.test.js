import { describe, expect, it } from 'vitest'
import { KIND_META, WRITABLE_KINDS, hasDetailPage, kindDetailPath, kindLabel, kindListPath } from './kinds'

describe('kind 路由映射', () => {
  it('五种 kind 都有中文名与列表页', () => {
    for (const kind of WRITABLE_KINDS) {
      expect(KIND_META[kind]).toBeTruthy()
      expect(kindLabel(kind)).not.toBe(kind)
      expect(kindListPath(kind)).toMatch(/^\//)
    }
  })

  it('只有文章与文档有详情页', () => {
    expect(hasDetailPage('article')).toBe(true)
    expect(hasDetailPage('doc')).toBe(true)
    expect(hasDetailPage('faq')).toBe(false)
    expect(hasDetailPage('reading')).toBe(false)
    expect(hasDetailPage('report')).toBe(false)
  })

  it('资源型 kind 回到列表页而不是 /articles/:id', () => {
    expect(kindDetailPath('faq', 7)).toBe('/search')
    expect(kindDetailPath('reading', 7)).toBe('/reading')
    expect(kindDetailPath('report', 7)).toBe('/reports')
    expect(kindDetailPath('article', 7)).toBe('/articles/7')
    expect(kindDetailPath('doc', 7)).toBe('/docs/7')
  })

  it('id 缺失时回落到列表页，未知 kind 兜底文章', () => {
    expect(kindDetailPath('doc', 0)).toBe('/docs')
    expect(kindDetailPath('article')).toBe('/articles')
    expect(kindDetailPath('weird', 3)).toBe('/articles/3')
    expect(kindListPath('weird')).toBe('/articles')
  })
})
