import { describe, expect, it } from 'vitest'
import { daypartOf, tintOffset } from './daypart.js'

function at(hour) {
  return new Date(2026, 11, 4, hour, 0, 0)
}

describe('daypartOf', () => {
  it('按小时划分 dawn/day/dusk/night', () => {
    expect(daypartOf(at(6))).toBe('dawn')
    expect(daypartOf(at(12))).toBe('day')
    expect(daypartOf(at(18))).toBe('dusk')
    expect(daypartOf(at(23))).toBe('night')
    expect(daypartOf(at(3))).toBe('night')
  })

  it('边界小时', () => {
    expect(daypartOf(at(5))).toBe('dawn')
    expect(daypartOf(at(9))).toBe('day')
    expect(daypartOf(at(17))).toBe('dusk')
    expect(daypartOf(at(20))).toBe('night')
  })

  it('非法 Date 收敛到 day', () => {
    expect(daypartOf(new Date('invalid'))).toBe('day')
    expect(daypartOf(99)).toBe('day')
  })
})

describe('tintOffset', () => {
  it('day 不偏移，night 反序，其余一位', () => {
    expect(tintOffset('day')).toBe(0)
    expect(tintOffset('dawn')).toBe(1)
    expect(tintOffset('dusk')).toBe(2)
    expect(tintOffset('night')).toBe(-1)
  })
})
