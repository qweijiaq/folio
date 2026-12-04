import { describe, expect, it } from 'vitest'
import { accumulateShift, countByInitiator, normalizeResources, pickLcp } from './webVitals.js'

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
