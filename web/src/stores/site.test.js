import { describe, expect, it } from 'vitest'
import { parseBoot, readBoot, takeBoot } from './site.js'

// 首屏引导数据由 Go 直出写入 <script type="application/json" id="folio-boot">，
// 这里只覆盖纯函数解析与缺失分支；DOM 取值交给 e2e 覆盖。
describe('parseBoot', () => {
  it('解析出 site 与 home', () => {
    const boot = parseBoot(JSON.stringify({ site: { name: '知微' }, home: { stats: { articles: 2 } } }))
    expect(boot.site.name).toBe('知微')
    expect(boot.home.stats.articles).toBe(2)
  })

  it('只有 site 时 home 为 null', () => {
    const boot = parseBoot(JSON.stringify({ site: { name: '知微' } }))
    expect(boot.home).toBe(null)
    expect(boot.site.name).toBe('知微')
  })

  it('空值与非法 JSON 一律返回 null', () => {
    expect(parseBoot(null)).toBe(null)
    expect(parseBoot(undefined)).toBe(null)
    expect(parseBoot('')).toBe(null)
    expect(parseBoot('   ')).toBe(null)
    expect(parseBoot('{oops')).toBe(null)
    expect(parseBoot('[]')).toBe(null)
    expect(parseBoot('"text"')).toBe(null)
  })

  it('没有可识别字段时返回 null', () => {
    expect(parseBoot(JSON.stringify({ other: 1 }))).toBe(null)
  })
})

describe('readBoot / takeBoot', () => {
  it('无 document 环境时安全返回 null', () => {
    expect(readBoot()).toBe(null)
    expect(takeBoot()).toBe(null)
  })
})
