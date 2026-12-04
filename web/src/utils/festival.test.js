import { describe, expect, it } from 'vitest'
import { festivalOf } from './festival.js'

function at(month, day) {
  return new Date(2026, month - 1, day)
}

describe('festivalOf', () => {
  it('命中圣诞', () => {
    expect(festivalOf(at(12, 24))?.id).toBe('christmas')
    expect(festivalOf(at(12, 25))?.id).toBe('christmas')
  })

  it('元旦跨年：12-31 与 01-01 都命中', () => {
    expect(festivalOf(at(12, 31))?.id).toBe('new-year')
    expect(festivalOf(at(1, 1))?.id).toBe('new-year')
  })

  it('非节日返回 null', () => {
    expect(festivalOf(at(3, 15))).toBeNull()
    expect(festivalOf(at(7, 4))).toBeNull()
  })

  it('非法 Date 返回 null', () => {
    expect(festivalOf(new Date('bad'))).toBeNull()
    expect(festivalOf(null)).toBeNull()
  })
})
