import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'
import { HAND_FONT_STACK, SANS_FONT_STACK, SERIF_FONT_STACK } from './fonts'

// 双写约定的守卫：CSS 不能 import JS，base.css 的 --hand / --serif / --sans
// 与 fonts.js 的三条导出必须逐字同序。这里直接把 base.css 读进来解析比对，
// 任何一侧单独改字体都会红，强迫两处一起改。
const baseCssPath = fileURLToPath(new URL('../styles/base.css', import.meta.url))

// base.css 是指向 base/*.css 的聚合入口；测试按 @import 递归展开，
// 令牌搬到哪个分块都仍能校验字体栈双写一致，也不要求测试知道分块文件名。
function readCssTree(path, seen = new Set()) {
  if (seen.has(path)) return ''
  seen.add(path)
  const text = readFileSync(path, 'utf8')
  return text.replace(/@import\s+['"]([^'"]+)['"];?/g, (_, spec) => {
    if (!spec.startsWith('.')) return ''
    return readCssTree(resolve(dirname(path), spec), seen)
  })
}

const baseCss = readCssTree(baseCssPath)

function cssCustomProp(name) {
  const match = baseCss.match(new RegExp(`--${name}:\\s*([^;]+);`))
  if (!match) throw new Error(`base.css 里找不到 --${name}`)
  // 折叠换行/缩进与逗号后的空格，只比较「字体名的顺序」。
  return normalise(match[1])
}

function normalise(stack) {
  return stack
    .split(',')
    .map((part) => part.trim())
    .filter(Boolean)
    .join(',')
}

describe('字体栈双写一致', () => {
  it('--hand 与 HAND_FONT_STACK 同序', () => {
    expect(normalise(HAND_FONT_STACK)).toBe(cssCustomProp('hand'))
  })

  it('--serif 与 SERIF_FONT_STACK 同序', () => {
    expect(normalise(SERIF_FONT_STACK)).toBe(cssCustomProp('serif'))
  })

  it('--sans 与 SANS_FONT_STACK 同序', () => {
    expect(normalise(SANS_FONT_STACK)).toBe(cssCustomProp('sans'))
  })
})

describe('手写体栈的平台回退次序', () => {
  const order = normalise(HAND_FONT_STACK).split(',')

  it('Noto / Source Han 排在 Songti / SimSun 之前', () => {
    // 次序反了，Linux/Android/无手写体的 Windows 会先落到宋体，手绘气质最早丢。
    const noto = order.indexOf('"Noto Serif CJK SC"')
    const simsun = order.indexOf('"SimSun"')
    expect(noto).toBeGreaterThan(-1)
    expect(simsun).toBeGreaterThan(-1)
    expect(noto).toBeLessThan(simsun)
  })

  it('mac 手写体仍是第一优先，Windows 楷体紧随其后', () => {
    expect(order.slice(0, 4)).toEqual(['"Hannotate SC"', '"HanziPen SC"', '"Kaiti SC"', '"STKaiti"'])
    expect(order.slice(4, 6)).toEqual(['"KaiTi"', '"Kaiti"'])
  })

  it('以 Georgia, serif 收尾，保证无 CJK 时西文仍有衬线', () => {
    expect(order.slice(-2)).toEqual(['Georgia', 'serif'])
  })
})

describe('canvas 侧不硬编码字体栈', () => {
  it('sketch.js 只从 fonts.js 取栈', () => {
    const sketch = readFileSync(fileURLToPath(new URL('./sketch.js', import.meta.url)), 'utf8')
    // 封面/头像改用规整无衬线（去手绘），栈仍统一从 fonts.js 取，不在本文件硬编码字体名。
    expect(sketch).toContain("import { SANS_FONT_STACK } from './fonts'")
    expect(sketch).not.toContain('Hannotate SC')
  })
})
