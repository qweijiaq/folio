import { describe, expect, it } from 'vitest'
import { changelog } from './changelog.js'
import { colorSchemes, tokensToCss } from './colorSchemes.js'
import { linkGroups } from './linkGroups.js'

describe('changelog', () => {
  it('按日期倒序，且每条含合法 tag', () => {
    const dates = changelog.map((e) => e.date)
    const sorted = [...dates].sort((a, b) => (a < b ? 1 : -1))
    expect(dates).toEqual(sorted)
    const tags = new Set(['feature', 'fix', 'perf', 'design'])
    for (const entry of changelog) {
      expect(entry.version).toBeTruthy()
      for (const item of entry.items) {
        expect(tags.has(item.tag), `未知 tag: ${item.tag}`).toBe(true)
      }
    }
  })
})

describe('colorSchemes', () => {
  it('每套配色都有名字、色板与 token', () => {
    for (const scheme of colorSchemes) {
      expect(scheme.name).toBeTruthy()
      expect(scheme.colors.length).toBeGreaterThan(0)
      expect(Object.keys(scheme.tokens).every((k) => k.startsWith('--'))).toBe(true)
    }
  })

  it('tokensToCss 只输出 -- 开头的字符串变量', () => {
    expect(tokensToCss({ '--accent': '#2f4f9e', bad: 'x', '--n': 5 })).toBe(':root {\n  --accent: #2f4f9e;\n}')
    expect(tokensToCss({})).toBe('')
    expect(tokensToCss(null)).toBe('')
  })
})

describe('linkGroups', () => {
  it('每组都有名称与链接，链接都有 url/title/desc', () => {
    expect(linkGroups.length).toBeGreaterThan(0)
    for (const group of linkGroups) {
      expect(group.name).toBeTruthy()
      expect(group.links.length).toBeGreaterThan(0)
      for (const link of group.links) {
        expect(link.url.startsWith('https://')).toBe(true)
        expect(link.title).toBeTruthy()
        expect(link.desc).toBeTruthy()
      }
    }
  })
})
