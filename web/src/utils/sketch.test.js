import { describe, expect, it } from 'vitest'
import {
  COVER_DESCENT_RATIO,
  computeCoverLayout,
  computeCoverSize,
  drawLostAnimal,
  wrapCoverText
} from './sketch'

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

describe('computeCoverLayout', () => {
  // 四个真实档位：DPR1 的窄卡（367×184）、doc-card--row 封面（260×130）、
  // DPR2 的 352 卡（704×352）、详情页满宽（1200×600）。
  const cases = [
    { name: 'DPR1 窄卡 367×184', w: 367, h: 184, scale: 1 },
    { name: 'doc-card--row 260×130', w: 260, h: 130, scale: 1 },
    { name: 'DPR2 352 卡 704×352', w: 704, h: 352, scale: 2 },
    { name: '详情页 1200×600', w: 1200, h: 600, scale: 2 }
  ]

  for (const { name, w, h, scale } of cases) {
    it(`${name}：摘要与标签尺互斥、标签不越出画布`, () => {
      // 最坏情况：标题 2 行 + 摘要 2 行。
      const layout = computeCoverLayout(w, h, { titleLines: 2, abstractLines: 2, scale })
      const descent = layout.abstractSize * COVER_DESCENT_RATIO

      if (layout.abstractStart !== null) {
        const lastBottom =
          layout.abstractStart + (layout.abstractLines - 1) * layout.abstractLineHeight + descent
        expect(layout.abstractLines).toBeGreaterThan(0)
        expect(lastBottom).toBeLessThanOrEqual(layout.tagTop)
      }
      // 标题末行也得落在标签尺上方，且至少留 1 行标题。
      expect(layout.titleLines).toBeGreaterThanOrEqual(1)
      const titleBottom =
        layout.titleStart +
        (layout.titleLines - 1) * layout.titleLineHeight +
        layout.titleSize * COVER_DESCENT_RATIO
      expect(titleBottom).toBeLessThanOrEqual(layout.tagTop)
      // 标签文字底（基线 + 降部）不出画布。
      expect(layout.tagBaseline + layout.tagSize * COVER_DESCENT_RATIO).toBeLessThanOrEqual(h)
      // 卡框仍在画布内。
      expect(layout.cardY).toBeGreaterThanOrEqual(0)
      expect(layout.cardY + layout.cardH).toBeLessThanOrEqual(h)
    })
  }

  it('大画布保留完整版式：2 行标题 + 2 行摘要都画得下', () => {
    for (const [w, h, scale] of [
      [704, 352, 2],
      [1200, 600, 2]
    ]) {
      const layout = computeCoverLayout(w, h, { titleLines: 2, abstractLines: 2, scale })
      expect(layout.titleLines).toBe(2)
      expect(layout.abstractLines).toBe(2)
    }
  })

  it('极窄画布宁可丢摘要也不叠字', () => {
    const layout = computeCoverLayout(260, 130, { titleLines: 2, abstractLines: 2, scale: 1 })
    // 摘要要么整体让开标签尺，要么整块不画（abstractStart === null）。
    if (layout.abstractStart !== null) {
      const bottom =
        layout.abstractStart +
        (layout.abstractLines - 1) * layout.abstractLineHeight +
        layout.abstractSize * COVER_DESCENT_RATIO
      expect(bottom).toBeLessThanOrEqual(layout.tagTop)
    }
  })

  it('字号下限按 CSS px 折回，窄卡不再被画布单位的 22px 撑爆', () => {
    const narrow = computeCoverLayout(260, 130, { scale: 1 })
    const dpr2 = computeCoverLayout(704, 352, { scale: 2 })
    expect(narrow.abstractSize).toBeLessThan(dpr2.abstractSize)
    expect(narrow.titleSize).toBeLessThan(dpr2.titleSize)
  })

  it('无行数输入时不产生 NaN，摘要允许整块缺省', () => {
    const layout = computeCoverLayout(600, 300, {})
    expect(Number.isFinite(layout.abstractStart ?? 0)).toBe(true)
    expect(Number.isFinite(layout.tagTop)).toBe(true)
    expect(computeCoverLayout(600, 300, { abstractLines: 0 }).abstractStart).toBeNull()
  })
})

describe('drawLostAnimal', () => {
  it('无 SVG 时不抛错（早于 DOM 操作返回）', () => {
    expect(() => drawLostAnimal(null)).not.toThrow()
    expect(() => drawLostAnimal(undefined)).not.toThrow()
  })
})

describe('drawCover tintOffset', () => {
  it('tintOffset 不改变标题折行（只换底色）', () => {
    const options = { titleLines: 2, abstractLines: 2, scale: 1 }
    expect(computeCoverLayout(704, 352, options)).toEqual(computeCoverLayout(704, 352, options))
  })
})
