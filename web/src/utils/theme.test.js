import { describe, expect, it } from 'vitest'
import { isTheme, nextTheme, resolveTheme, themeColor, themeLabel, THEMES } from './theme.js'

describe('resolveTheme', () => {
  it('显式存储值优先', () => {
    expect(resolveTheme('dark', false)).toBe('dark')
    expect(resolveTheme('terminal', false)).toBe('terminal')
    expect(resolveTheme('paper', true)).toBe('paper')
  })

  it('非法值跟随系统偏好', () => {
    expect(resolveTheme(null, true)).toBe('dark')
    expect(resolveTheme(null, false)).toBe('light')
    expect(resolveTheme('nope', true)).toBe('dark')
    expect(resolveTheme('', false)).toBe('light')
  })
})

describe('nextTheme', () => {
  it('四态循环 light → dark → terminal → paper → light', () => {
    expect(nextTheme('light')).toBe('dark')
    expect(nextTheme('dark')).toBe('terminal')
    expect(nextTheme('terminal')).toBe('paper')
    expect(nextTheme('paper')).toBe('light')
  })

  it('未知值落到第一个主题', () => {
    expect(nextTheme('whatever')).toBe('light')
    expect(nextTheme(undefined)).toBe('light')
  })

  it('循环一圈回到起点', () => {
    let theme = 'light'
    for (let i = 0; i < THEMES.length; i += 1) theme = nextTheme(theme)
    expect(theme).toBe('light')
  })
})

describe('theme meta', () => {
  it('每个主题都有颜色与标签', () => {
    for (const theme of THEMES) {
      expect(themeColor(theme)).toMatch(/^#[0-9a-f]{6}$/i)
      expect(themeLabel(theme)).toBeTruthy()
      expect(isTheme(theme)).toBe(true)
    }
  })

  it('未知主题回退浅色元信息', () => {
    expect(themeColor('nope')).toBe(themeColor('light'))
    expect(themeLabel('nope')).toBe(themeLabel('light'))
  })
})
