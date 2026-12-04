import { describe, expect, it } from 'vitest'
import { accumulateShift, countByInitiator, countSince, normalizeResources, pickLcp, selectSince } from './webVitals.js'

describe('accumulateShift', () => {
  it('只累加 !hadRecentInput 的 value', () => {
    let state = { value: 0, lastAt: 0, windowStart: 0 }
    state = accumulateShift(state, { value: 0.05, startTime: 100, hadRecentInput: false })
    state = accumulateShift(state, { value: 0.5, startTime: 300, hadRecentInput: true })
    state = accumulateShift(state, { value: 0.02, startTime: 600, hadRecentInput: false })
    expect(state.value).toBeCloseTo(0.07)
  })

  it('间隔超 1 秒重新开窗', () => {
    let state = { value: 0, lastAt: 0, windowStart: 0 }
    state = accumulateShift(state, { value: 0.1, startTime: 100, hadRecentInput: false })
    state = accumulateShift(state, { value: 0.2, startTime: 2000, hadRecentInput: false })
    expect(state.value).toBeCloseTo(0.2)
    expect(state.sessionMax).toBeCloseTo(0.2)
  })

  it('记录会话内最大值', () => {
    let state = { value: 0, lastAt: 0, windowStart: 0 }
    state = accumulateShift(state, { value: 0.12, startTime: 100, hadRecentInput: false })
    state = accumulateShift(state, { value: 0.03, startTime: 1200, hadRecentInput: false })
    expect(state.sessionMax).toBeCloseTo(0.12)
  })

  it('空条目原样返回', () => {
    const state = { value: 0.1, lastAt: 5 }
    expect(accumulateShift(state, null)).toEqual(state)
  })
})

describe('pickLcp', () => {
  it('取 size 最大的最新条目', () => {
    let current = null
    current = pickLcp(current, { startTime: 100, size: 10 })
    current = pickLcp(current, { startTime: 300, size: 40 })
    current = pickLcp(current, { startTime: 400, size: 20 })
    expect(current).toEqual({ time: 300, size: 40 })
  })

  it('空条目不改当前值', () => {
    const current = { time: 1, size: 2 }
    expect(pickLcp(current, null)).toBe(current)
  })
})

describe('normalizeResources', () => {
  it('按 startTime 排序并剥离查询串', () => {
    const items = normalizeResources([
      { name: 'https://x/api/site?token=secret', startTime: 200, duration: 50, initiatorType: 'fetch' },
      { name: 'https://x/assets/a.js', startTime: 10, duration: 100, initiatorType: 'script' }
    ])
    expect(items.map((item) => item.name)).toEqual(['https://x/assets/a.js', 'https://x/api/site'])
    expect(items[1].tone).toBe('fetch')
  })

  it('归一化时长与起点比例', () => {
    const items = normalizeResources([
      { name: '/a.js', startTime: 0, duration: 100, initiatorType: 'script' },
      { name: '/b.css', startTime: 50, duration: 50, initiatorType: 'css' }
    ])
    expect(items[1].offsetRatio).toBeCloseTo(0.5)
    expect(items[1].widthRatio).toBeCloseTo(0.5)
    expect(items[0].widthRatio).toBeCloseTo(1)
  })

  it('空输入返回空数组', () => {
    expect(normalizeResources(null)).toEqual([])
    expect(normalizeResources([])).toEqual([])
  })
})

describe('countByInitiator', () => {
  it('按类型计数', () => {
    expect(
      countByInitiator([{ initiatorType: 'script' }, { initiatorType: 'script' }, { initiatorType: 'fetch' }])
    ).toEqual({ script: 2, fetch: 1 })
  })
})

describe('countSince', () => {
  it('startTime 等于 since 的条目计入（路由切换那一刻落地的请求算本次）', () => {
    const entries = [
      { name: '/a.js', startTime: 100 },
      { name: '/b.css', startTime: 250.5 }
    ]
    expect(countSince(entries, 250.5)).toBe(1)
    expect(countSince(entries, 100)).toBe(2)
  })

  it('startTime 小于 since 的条目不计入', () => {
    const entries = [
      { name: '/a.js', startTime: 99.99 },
      { name: '/b.css', startTime: 100 }
    ]
    expect(countSince(entries, 100)).toBe(1)
  })

  it('空数组 / 非数组返回 0', () => {
    expect(countSince([], 0)).toBe(0)
    expect(countSince(null, 0)).toBe(0)
    expect(countSince(undefined, 100)).toBe(0)
  })

  it('缺失 startTime 的条目按 0 处理，只在 since ≤ 0 时计入', () => {
    const entries = [{ name: '/a.js' }, { name: '/b.css', startTime: 500 }]
    expect(countSince(entries, 0)).toBe(2)
    expect(countSince(entries, 1)).toBe(1)
  })
})

describe('selectSince', () => {
  it('与 countSince 同口径：过滤出 startTime >= since 的条目且保持原顺序', () => {
    const entries = [
      { name: '/a.js', startTime: 10 },
      { name: '/b.css', startTime: 500 },
      { name: '/c.png', startTime: 800 }
    ]
    expect(selectSince(entries, 500).map((item) => item.name)).toEqual(['/b.css', '/c.png'])
    expect(selectSince(entries, 500).length).toBe(countSince(entries, 500))
    expect(selectSince(null, 0)).toEqual([])
  })
})
