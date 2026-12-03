import { describe, expect, it } from 'vitest'
import { computeCoverSize, wrapCoverText } from './sketch'

// 假 ctx：按 1 字符 = size/2 px 量宽（近似全角中文），足以驱动折行逻辑。
function fakeCtx(size = 20) {
  return {
    font: `${size}px sans-serif`,
    measureText(text) {
      return { width: Array.from(String(text)).length * size * 0.5 }
    }
  }
}

describe('computeCoverSize', () => {
  it('352px 卡在 3x 屏上封顶 2x DPR', () => {
    expect(computeCoverSize(352, 3)).toEqual({ w: 704, h: 352 })
  })

  it('508px 卡在 1x 屏上按原尺寸', () => {
    expect(computeCoverSize(508, 1)).toEqual({ w: 508, h: 254 })
  })

  it('超过 1200 宽时封顶，高度仍守恒 2:1', () => {
    expect(computeCoverSize(900, 2)).toEqual({ w: 1200, h: 600 })
    expect(computeCoverSize(5000, 2)).toEqual({ w: 1200, h: 600 })
  })

  it('非法/零尺寸回落到默认 2:1 画布，不产生 NaN', () => {
    expect(computeCoverSize(0, 2)).toEqual({ w: 600, h: 300 })
    expect(computeCoverSize(Number.NaN, 2)).toEqual({ w: 600, h: 300 })
    expect(computeCoverSize(352, Number.NaN)).toEqual({ w: 352, h: 176 })
    expect(computeCoverSize(-10, 0)).toEqual({ w: 600, h: 300 })
    expect(computeCoverSize(640, 0)).toEqual({ w: 640, h: 320 })
  })
})

describe('wrapCoverText', () => {
  it('短句不折，返回单行', () => {
    const ctx = fakeCtx(20)
    expect(wrapCoverText(ctx, '短句', 200, 2)).toEqual(['短句'])
  })

  it('恰好两行时全部保留、不追加省略号', () => {
    const ctx = fakeCtx(20) // 每字 10px，maxWidth 100 → 每行 10 字
    const text = '一'.repeat(20)
    expect(wrapCoverText(ctx, text, 100, 2)).toEqual(['一'.repeat(10), '一'.repeat(10)])
  })

  it('超过行数上限时截断并只在尾行追加省略号', () => {
    const ctx = fakeCtx(20)
    const lines = wrapCoverText(ctx, '一'.repeat(40), 100, 2)
    expect(lines).toHaveLength(2)
    expect(lines[1].endsWith('…')).toBe(true)
    expect(lines[0]).not.toContain('…')
  })

  it('单行就放不下时整行省略，且省略后不超宽', () => {
    const ctx = fakeCtx(20)
    const lines = wrapCoverText(ctx, '一'.repeat(6), 20, 1)
    expect(lines).toHaveLength(1)
    expect(lines[0]).toBe('一…')
  })

  it('空文本返回空数组，不产生空行', () => {
    const ctx = fakeCtx(20)
    expect(wrapCoverText(ctx, '', 100, 2)).toEqual([])
    expect(wrapCoverText(ctx, '   ', 100, 2)).toEqual([])
  })
})
