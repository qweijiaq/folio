import { describe, expect, it } from 'vitest'
import { aboutDescription, clipRunes, squeezeBio } from './meta'

// 这组用例是「服务端 seo.go aboutDescription 的镜像」：同一份输入，
// 客户端必须给出与 SSR 直出逐字相同的描述，否则禁 JS 首屏与 JS 接管后分叉。
describe('squeezeBio', () => {
  it('多行、制表与连续空白压成单个半角空格', () => {
    expect(squeezeBio('第一行\n第二行\t第三行')).toBe('第一行 第二行 第三行')
    expect(squeezeBio('  a \n\n\t b  ')).toBe('a b')
  })

  it('按 Go strings.Fields 的字符集切词（全角空格、不换行空格也算空白）', () => {
    expect(squeezeBio('独立\u3000开发者')).toBe('独立 开发者')
    expect(squeezeBio('a\u00a0b')).toBe('a b')
  })

  it('非字符串输入一律当空', () => {
    expect(squeezeBio(undefined)).toBe('')
    expect(squeezeBio(null)).toBe('')
    expect(squeezeBio(42)).toBe('')
  })
})

describe('clipRunes', () => {
  it('不超过上限时原样返回', () => {
    expect(clipRunes('短句', 120)).toBe('短句')
    expect(clipRunes('', 120)).toBe('')
  })

  it('按码点截断，不切断代理对', () => {
    // 60 个 emoji = 120 个 UTF-16 单元：用 .slice(120) 会得到 60 个完整 emoji 之外
    // 的半个字符，按码点截断则恰好保留 60 个。
    const emoji = '👋'.repeat(130)
    expect(Array.from(clipRunes(emoji, 120))).toHaveLength(120)
    expect(clipRunes(emoji, 120).includes('\uFFFD')).toBe(false)
  })

  it('120 边界：正好 120 字不截，121 字截掉尾字', () => {
    const exact = '写'.repeat(120)
    expect(clipRunes(exact, 120)).toBe(exact)
    const over = '写'.repeat(121)
    expect(clipRunes(over, 120)).toBe('写'.repeat(120))
  })
})

describe('aboutDescription', () => {
  it('有自述时直接用（压行 + 截断），不拼中性文案', () => {
    const desc = aboutDescription({ name: '维嘉', bio: '独立开发者。\n用 Go 和 Vue。' }, '知微')
    expect(desc).toBe('独立开发者。 用 Go 和 Vue。')
  })

  it('长自述按 rune 截 120', () => {
    const desc = aboutDescription({ name: '维嘉', bio: '写'.repeat(500) }, '知微')
    expect(Array.from(desc)).toHaveLength(120)
    expect(desc).toBe('写'.repeat(120))
  })

  it('空自述回落中性文案，主语取站主名', () => {
    expect(aboutDescription({ name: '维嘉', bio: '' }, '知微')).toBe(
      '了解 维嘉：在做的事、擅长领域、精选作品与联系方式。'
    )
    // 只有空白的自述等同没写。
    expect(aboutDescription({ name: '维嘉', bio: '  \n\t ' }, '知微')).toBe(
      '了解 维嘉：在做的事、擅长领域、精选作品与联系方式。'
    )
  })

  it('站主名缺失时退回站名，不留空主语', () => {
    expect(aboutDescription({ bio: '' }, '知微')).toBe('了解 知微：在做的事、擅长领域、精选作品与联系方式。')
    expect(aboutDescription({ name: '   ', bio: '' }, '知微')).toBe(
      '了解 知微：在做的事、擅长领域、精选作品与联系方式。'
    )
  })

  it('owner 为 null/undefined 也能给出文案，不抛错', () => {
    expect(aboutDescription(null, '知微')).toBe('了解 知微：在做的事、擅长领域、精选作品与联系方式。')
    expect(aboutDescription(undefined, '')).toBe('了解 ：在做的事、擅长领域、精选作品与联系方式。')
  })
})
