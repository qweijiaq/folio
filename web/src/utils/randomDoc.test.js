import { describe, expect, it } from 'vitest'
import { pickRandomDoc } from './randomDoc.js'

const list = [{ id: 1 }, { id: 2 }, { id: 3 }]

describe('pickRandomDoc', () => {
  it('空列表返回 null', () => {
    expect(pickRandomDoc([])).toBeNull()
    expect(pickRandomDoc(null)).toBeNull()
    expect(pickRandomDoc(undefined)).toBeNull()
  })

  it('按注入的随机数取索引', () => {
    expect(pickRandomDoc(list, () => 0).id).toBe(1)
    expect(pickRandomDoc(list, () => 0.5).id).toBe(2)
    expect(pickRandomDoc(list, () => 0.99).id).toBe(3)
  })

  it('边界：random()=1 不越界', () => {
    expect(pickRandomDoc(list, () => 1).id).toBe(3)
  })

  it('边界：负数与 NaN 收敛到首个', () => {
    expect(pickRandomDoc(list, () => -1).id).toBe(1)
    expect(pickRandomDoc(list, () => NaN).id).toBe(1)
  })
})
