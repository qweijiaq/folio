import { describe, expect, it } from 'vitest'
import { buildPath, estimateMinutes, isRead } from './learningPath.js'

describe('estimateMinutes', () => {
  it('按约 300 字/分钟估算，最少 1 分钟', () => {
    expect(estimateMinutes({ title: '短', abstract: '' })).toBe(1)
    expect(estimateMinutes({ title: 'x'.repeat(600), abstract: '' })).toBe(2)
    expect(estimateMinutes({})).toBe(1)
  })
})

describe('buildPath', () => {
  it('保持顺序并加序号与时长', () => {
    const path = buildPath([{ id: 10, title: '一' }, { id: 11, title: '二' }])
    expect(path.map((item) => item.order)).toEqual([1, 2])
    expect(path[0].id).toBe(10)
    expect(path[0].minutes).toBeGreaterThanOrEqual(1)
  })

  it('空输入返回空数组', () => {
    expect(buildPath([])).toEqual([])
    expect(buildPath(null)).toEqual([])
  })
})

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
