import { describe, expect, it } from 'vitest'
import { isRead, seriesProgress } from './seriesProgress.js'

describe('isRead', () => {
  it('history 命中 id 视为已读', () => {
    expect(isRead(10, [{ id: 10 }, { id: 11 }])).toBe(true)
    expect(isRead(12, [{ id: 10 }])).toBe(false)
  })

  it('兼容 docID 与 { doc: { id } }；空历史返回 false', () => {
    expect(isRead(5, [{ docID: 5 }])).toBe(true)
    expect(isRead(5, [{ doc: { id: 5 } }])).toBe(true)
    expect(isRead(5, null)).toBe(false)
    expect(isRead(5, [])).toBe(false)
  })
})


describe('seriesProgress', () => {
  const items = [{ id: 1, title: '一' }, { id: 2, title: '二' }, { id: 3, title: '三' }]

  it('未读时从第一篇开始', () => {
    expect(seriesProgress(items, [])).toMatchObject({ total: 3, read: 0, allRead: false, nextId: 1, nextTitle: '一' })
  })

  it('读到一半时继续下一篇未读', () => {
    expect(seriesProgress(items, [{ id: 1 }])).toMatchObject({ read: 1, allRead: false, nextId: 2, nextTitle: '二' })
  })

  it('跳读也按顺序指向第一篇未读', () => {
    expect(seriesProgress(items, [{ id: 1 }, { id: 3 }])).toMatchObject({ read: 2, allRead: false, nextId: 2 })
  })

  it('全部读完时回到第一篇再读', () => {
    expect(seriesProgress(items, [{ id: 1 }, { id: 2 }, { id: 3 }])).toMatchObject({ read: 3, allRead: true, nextId: 1 })
  })

  it('空合集返回空进度', () => {
    expect(seriesProgress([], [])).toMatchObject({ total: 0, read: 0, allRead: false, nextId: null })
    expect(seriesProgress(null, null)).toMatchObject({ total: 0, read: 0, nextId: null })
  })
})
