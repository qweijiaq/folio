import { describe, expect, it } from 'vitest'
import { cacheStrategy, isDenied, isPublicApi, isStaticAsset } from './swPolicy.js'

function req(path, { method = 'GET', headers = {} } = {}) {
  return {
    method,
    url: `https://folio.test${path}`,
    headers: { get: (name) => headers[name] || headers[name.toLowerCase()] || null }
  }
}

describe('cacheStrategy 隐私白名单', () => {
  it('私信/AI/管理端/通知一律不缓存', () => {
    for (const path of ['/api/me', '/api/me/history', '/api/messages/with/x', '/api/ai/ask', '/api/admin/stats', '/api/ws', '/api/auth/login']) {
      expect(cacheStrategy(req(path))).toBeNull()
    }
  })

  it('带 Cookie/Authorization 的非静态请求不缓存', () => {
    expect(cacheStrategy(req('/api/docs', { headers: { cookie: 'folio_token=x' } }))).toBeNull()
    expect(cacheStrategy(req('/articles/1', { headers: { authorization: 'Bearer x' } }))).toBeNull()
  })

  it('公开读 API 走 api 策略', () => {
    expect(cacheStrategy(req('/api/docs'))).toBe('api')
    expect(cacheStrategy(req('/api/site'))).toBe('api')
    expect(cacheStrategy(req('/api/doc-tree'))).toBe('api')
  })

  it('静态资源走 static 策略（即使带凭据也行）', () => {
    expect(cacheStrategy(req('/assets/index-abc.js'))).toBe('static')
    expect(cacheStrategy(req('/theme-boot.js', { headers: { cookie: 'x' } }))).toBe('static')
  })

  it('页面 HTML 走 page 策略，POST 不缓存', () => {
    expect(cacheStrategy(req('/articles/1'))).toBe('page')
    expect(cacheStrategy(req('/api/docs', { method: 'POST' }))).toBeNull()
  })
})

describe('helpers', () => {
  it('isStaticAsset / isPublicApi / isDenied', () => {
    expect(isStaticAsset(new URL('https://x/assets/a.js'))).toBe(true)
    expect(isPublicApi(new URL('https://x/api/docs'))).toBe(true)
    expect(isDenied(new URL('https://x/api/messages'))).toBe(true)
  })
})
