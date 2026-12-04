import { describe, expect, it } from 'vitest'
import { presenceLabel } from './usePresence.js'

describe('presenceLabel', () => {
  it('count>=2 显示当前在读人数', () => {
    expect(presenceLabel(2, 10)).toBe('当前 2 人在读')
    expect(presenceLabel(5, 0)).toBe('当前 5 人在读')
  })

  it('count<=1 回退到最近 24 小时读过人数', () => {
    expect(presenceLabel(1, 12)).toBe('最近 24 小时 12 人读过')
    expect(presenceLabel(0, 3)).toBe('最近 24 小时 3 人读过')
  })

  it('都没有时不显示（空串，绝不显示「0 人在读」）', () => {
    expect(presenceLabel(0, 0)).toBe('')
    expect(presenceLabel(1, 0)).toBe('')
    expect(presenceLabel(0, undefined)).toBe('')
  })
})
