import { describe, expect, it } from 'vitest'
import { KIND_META, WRITABLE_KINDS, hasDetailPage, kindDetailPath, kindLabel, kindListPath } from './kinds'

describe('kind 路由映射', () => {
  it('可写 kind 都有中文名与列表页', () => {
    expect(WRITABLE_KINDS).toEqual(['article', 'doc'])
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
  })

  it('旧问答链接打开原 ID 的知识库文档', () => {
    expect(kindDetailPath('faq', 7)).toBe('/docs/7')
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
