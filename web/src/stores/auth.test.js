import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { auth, logoutLocal, refreshMe } from './auth.js'

// node 环境用 Map 模拟 Web Storage，验证 logoutLocal 的用户命名空间清理。
function makeStorage() {
  const map = new Map()
  return {
    get length() {
      return map.size
    },
    key(i) {
      return Array.from(map.keys())[i] ?? null
    },
    getItem(k) {
      return map.has(k) ? map.get(k) : null
    },
    setItem(k, v) {
      map.set(k, String(v))
    },
    removeItem(k) {
      map.delete(k)
    }
  }
}

let ls
let ss

beforeEach(() => {
  ls = makeStorage()
  ss = makeStorage()
  globalThis.localStorage = ls
  globalThis.sessionStorage = ss
})

afterEach(() => {
  delete globalThis.localStorage
  delete globalThis.sessionStorage
})

describe('logoutLocal 用户数据清理', () => {
  it('清除当前用户的图片缓存/草稿/搜索历史与 AI 密钥，保留设备偏好与他人数据', () => {
    ls.setItem('folio.publish.images.v1.7', '{}')
    ls.setItem('folio.publish.images.v1.8', '{}')
    ls.setItem('folio.draft:7:12', '{"title":"x"}')
    ls.setItem('folio.draft:7:new:article', '{"title":"y"}')
    ls.setItem('folio.draft:8:12', '{"title":"z"}')
    ls.setItem('folio.search.history.7', '["go"]')
    ls.setItem('folio.search.history', '["legacy"]')
    ls.setItem('folio.theme', 'dark')
    ls.setItem('folio.ai.provider', 'deepseek')
    ls.setItem('folio.editor.fieldsCollapsed', '1')
    ss.setItem('folio.ai.key.deepseek', 'sk-test')
    ss.setItem('folio.refresh:7:/write', 'draft')
    ss.setItem('folio.refresh:8:/write', 'other')
    ss.setItem('folio.other.session', 'keep')

    auth.user = { id: 7, username: 'jia' }
    logoutLocal()

    expect(auth.user).toBeNull()
    expect(ls.getItem('folio.publish.images.v1.7')).toBeNull()
    expect(ls.getItem('folio.draft:7:12')).toBeNull()
    expect(ls.getItem('folio.draft:7:new:article')).toBeNull()
    expect(ls.getItem('folio.search.history.7')).toBeNull()
    // 命名空间化之前的旧全局键也一并清掉
    expect(ls.getItem('folio.search.history')).toBeNull()
    // 其他用户的数据与设备偏好不动
    expect(ls.getItem('folio.publish.images.v1.8')).not.toBeNull()
    expect(ls.getItem('folio.draft:8:12')).not.toBeNull()
    expect(ls.getItem('folio.theme')).toBe('dark')
    expect(ls.getItem('folio.ai.provider')).toBe('deepseek')
    expect(ls.getItem('folio.editor.fieldsCollapsed')).toBe('1')
    expect(ss.getItem('folio.ai.key.deepseek')).toBeNull()
    expect(ss.getItem('folio.refresh:7:/write')).toBeNull()
    expect(ss.getItem('folio.refresh:8:/write')).toBe('other')
    expect(ss.getItem('folio.other.session')).toBe('keep')
  })

  it('未登录状态下调用不清除任何用户命名空间数据', () => {
    ls.setItem('folio.publish.images.v1.7', '{}')
    ls.setItem('folio.theme', 'light')
    auth.user = null
    logoutLocal()
    expect(ls.getItem('folio.publish.images.v1.7')).not.toBeNull()
    expect(ls.getItem('folio.theme')).toBe('light')
    expect(auth.user).toBeNull()
  })
})

// 探活失败不等于会话失效：网络抖动 / 超时 / 503 都不能把人踢下线，
// 只有服务端明确 401/403 才清用户态（第 3 条：DB 抖一下前端被登出的根因）。
describe('refreshMe 只对 401/403 清用户态', () => {
  async function withMockGet(impl, fn) {
    const { api } = await import('../api/client.js')
    const original = api.get
    api.get = impl
    try {
      return await fn()
    } finally {
      api.get = original
    }
  }

  it('未登录探活返回 200 + user:null 时静默置空，不报错', async () => {
    auth.user = null
    auth.ready = false
    await withMockGet(
      async (path) => {
        expect(path).toBe('/session')
        return { user: null }
      },
      () => refreshMe()
    )
    expect(auth.user).toBeNull()
    expect(auth.ready).toBe(true)
  })

  it('网络错误（status 0）保持登录态', async () => {
    auth.user = { id: 7, username: 'jia' }
    auth.ready = false
    const { ApiError } = await import('../api/client.js')
    await withMockGet(
      async () => {
        throw new ApiError('网络连接失败', 0)
      },
      () => refreshMe()
    )
    expect(auth.user?.id).toBe(7)
    expect(auth.ready).toBe(true)
  })

  it('503 服务不可用也保持登录态', async () => {
    auth.user = { id: 8, username: 'jia' }
    const { ApiError } = await import('../api/client.js')
    await withMockGet(
      async () => {
        throw new ApiError('服务暂时不可用', 503)
      },
      () => refreshMe()
    )
    expect(auth.user?.id).toBe(8)
  })

  it('401 明确失效才清空用户态', async () => {
    auth.user = { id: 9, username: 'jia' }
    const { ApiError } = await import('../api/client.js')
    await withMockGet(
      async () => {
        throw new ApiError('未登录', 401)
      },
      () => refreshMe()
    )
    expect(auth.user).toBeNull()
  })
})
