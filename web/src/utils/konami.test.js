import { describe, expect, it } from 'vitest'
import { createKonami, KONAMI_SEQUENCE } from './konami.js'

function feedAll(matcher, keys, start = 0, step = 50) {
  let t = start
  let hit = false
  for (const key of keys) {
    t += step
    if (matcher.feed(key, t)) hit = true
  }
  return hit
}

describe('createKonami', () => {
  it('正确序列命中一次', () => {
    const m = createKonami()
    expect(feedAll(m, KONAMI_SEQUENCE)).toBe(true)
  })

  it('大小写不敏感', () => {
    const m = createKonami()
    const upper = KONAMI_SEQUENCE.map((k) => (k.length === 1 ? k.toUpperCase() : k))
    expect(feedAll(m, upper)).toBe(true)
  })

  it('超序列不触发', () => {
    const m = createKonami()
    const wrong = ['ArrowUp', 'ArrowUp', 'ArrowDown', 'ArrowLeft', 'b', 'a']
    expect(feedAll(m, wrong)).toBe(false)
  })

  it('超时重置：超过 timeout 后必须重新开始', () => {
    const m = createKonami({ timeout: 1000 })
    feedAll(m, KONAMI_SEQUENCE.slice(0, 6), 0, 100)
    // 停 3 秒，再从第 7 个键开始不可能命中
    const hit = feedAll(m, KONAMI_SEQUENCE.slice(6), 3000, 50)
    expect(hit).toBe(false)
    expect(m.progress).toBeGreaterThanOrEqual(0)
  })

  it('完整序列后可以在超时内再来一次', () => {
    const m = createKonami({ timeout: 5000 })
    expect(feedAll(m, KONAMI_SEQUENCE)).toBe(true)
    expect(feedAll(m, KONAMI_SEQUENCE, 600, 50)).toBe(true)
  })

  it('失配后恰以首键重开', () => {
    const m = createKonami()
    m.feed('ArrowUp', 10)
    m.feed('x', 20)
    expect(m.progress).toBe(0)
    m.feed('ArrowUp', 30)
    expect(m.progress).toBe(1)
  })
})
