import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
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

// loadHome 是首屏数据的唯一入口：同一轮导航里 App 与路由组件都会调它，
// 只能产生一次 /site。这里用 mock 的 api.get 数调用次数。
describe('loadHome 去重', () => {
  let get

  beforeEach(async () => {
    vi.resetModules()
    get = vi.fn().mockResolvedValue({ site: { name: '知微' }, stats: { articles: 1 } })
    vi.doMock('../api/client', () => ({ api: { get } }))
    vi.useFakeTimers()
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.doUnmock('../api/client')
  })

  it('并发调用共享同一个请求', async () => {
    const { loadHome, site } = await import('./site.js')
    const [a, b] = await Promise.all([loadHome(), loadHome()])
    expect(get).toHaveBeenCalledTimes(1)
    expect(a).toBe(b)
    // 命中的 site 要合并进 store，供页脚与身份行使用。
    expect(site.name).toBe('知微')
    expect(site.loaded).toBe(true)
  })

  it('刚落地的数据在复用窗口内不再发请求', async () => {
    const { loadHome } = await import('./site.js')
    await loadHome()
    vi.advanceTimersByTime(600)
    await loadHome()
    expect(get).toHaveBeenCalledTimes(1)
  })

  it('超出复用窗口后重新请求（SPA 回访要拿到最新数据）', async () => {
    const { loadHome } = await import('./site.js')
    await loadHome()
    vi.advanceTimersByTime(1500)
    await loadHome()
    expect(get).toHaveBeenCalledTimes(2)
  })

  it('请求失败时不缓存失败结果，下一次照常重试', async () => {
    get.mockRejectedValueOnce(new Error('boom')).mockResolvedValueOnce({ site: { name: '知微' } })
    const { loadHome } = await import('./site.js')
    await expect(loadHome()).rejects.toThrow('boom')
    const data = await loadHome()
    expect(get).toHaveBeenCalledTimes(2)
    expect(data.site.name).toBe('知微')
  })
})
