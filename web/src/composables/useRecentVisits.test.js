import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { clearRecentVisits, getRecentVisits, recordVisit } from './useRecentVisits.js'

function makeStorage() {
  const map = new Map()
  return {
    getItem: (k) => (map.has(k) ? map.get(k) : null),
    setItem: (k, v) => map.set(k, String(v)),
    removeItem: (k) => map.delete(k)
  }
}

let ls
beforeEach(() => {
  ls = makeStorage()
  globalThis.localStorage = ls
})
afterEach(() => {
  delete globalThis.localStorage
})

describe('recordVisit / getRecentVisits', () => {
  it('只记录内容详情页', () => {
    recordVisit({ path: '/articles/1', title: 'A', kind: 'article' })
    recordVisit({ path: '/', title: '首页' })
    recordVisit({ path: '/docs/2', title: 'B', kind: 'doc' })
    const paths = getRecentVisits().map((v) => v.path)
    expect(paths).toEqual(['/docs/2', '/articles/1'])
  })

  it('去重：同路径只留最新一条且在最前', () => {
    recordVisit({ path: '/articles/1', title: 'A' })
    recordVisit({ path: '/articles/2', title: 'B' })
    recordVisit({ path: '/articles/1', title: 'A2' })
    const paths = getRecentVisits().map((v) => v.path)
    expect(paths).toEqual(['/articles/1', '/articles/2'])
    expect(getRecentVisits()[0].title).toBe('A2')
  })

  it('上限 5 条', () => {
    for (let i = 1; i <= 8; i += 1) recordVisit({ path: `/articles/${i}`, title: `T${i}` })
    expect(getRecentVisits()).toHaveLength(5)
  })

  it('坏 JSON 回退空数组', () => {
    ls.setItem('folio.recentVisits', '{not json')
    expect(getRecentVisits()).toEqual([])
  })

  it('clear 清空', () => {
    recordVisit({ path: '/articles/1', title: 'A' })
    clearRecentVisits()
    expect(getRecentVisits()).toEqual([])
  })
})
