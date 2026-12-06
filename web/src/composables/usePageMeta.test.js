import { describe, expect, it } from 'vitest'
import { canonicalHref } from './usePageMeta.js'

// §C1 软 404：404/登录/后台这类 noindex 页面不能写自指 canonical。
// canonicalHref 是纯函数，取值规则可脱离 DOM 直接单测。

describe('canonicalHref', () => {
  it('显式给了 url 时优先用 url（搜索页 /search 依赖这条）', () => {
    expect(canonicalHref({ url: '/search', noindex: true }, 'https://site.test/search?q=go')).toBe('/search')
  })

  it('noindex 且没有 url 时不写 canonical（404 页）', () => {
    expect(canonicalHref({ noindex: true }, 'https://site.test/articles/999999')).toBe('')
  })

  it('普通页没有 url 时回落到当前地址（列表页、关于页）', () => {
    expect(canonicalHref({}, 'https://site.test/projects')).toBe('https://site.test/projects')
  })

  it('空 meta 不抛错并回落到当前地址', () => {
    expect(canonicalHref(undefined, 'https://site.test/')).toBe('https://site.test/')
    expect(canonicalHref({}, '')).toBe('')
  })
})
