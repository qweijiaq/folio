import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

// 纯 node 环境：window/fetch 用桩驱动 client 内核（参考 useRealtime.test.js 的做法）。
let unauthorizedEvents

function makeResponse(status, payload, { json = true } = {}) {
  return {
    ok: status >= 200 && status < 300,
    status,
    headers: { get: () => (json ? 'application/json' : 'text/plain') },
    json: async () => payload,
    text: async () => JSON.stringify(payload)
  }
}

// 尊重 signal 的 fetch 桩：abort 时以 signal.reason 拒绝。
function abortableFetch(payload) {
  return vi.fn(
    (url, init) =>
      new Promise((resolve, reject) => {
        if (init?.signal) {
          init.signal.addEventListener('abort', () => reject(init.signal.reason), { once: true })
        }
        if (payload) resolve(payload)
      })
  )
}

async function loadClient() {
  vi.resetModules()
  return await import('./client.js')
}

beforeEach(() => {
  unauthorizedEvents = []
  globalThis.window = {
    location: { origin: 'http://test.local' },
    dispatchEvent: (event) => {
      unauthorizedEvents.push(event.type)
      return true
    }
  }
})

afterEach(() => {
  delete globalThis.window
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

describe('api client', () => {
  it('并发的多个 401 只派发一次 folio:unauthorized', async () => {
    const { api } = await loadClient()
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => makeResponse(401, { error: '登录已失效' }))
    )
    const results = await Promise.allSettled([api.get('/a'), api.get('/b'), api.post('/c', {})])
    expect(unauthorizedEvents).toEqual(['folio:unauthorized'])
    expect(results.every((r) => r.status === 'rejected')).toBe(true)
  })

  it('超时后 abort 并抛 ApiError(status=0, 请求超时)', async () => {
    vi.useFakeTimers()
    const { api } = await loadClient()
    vi.stubGlobal('fetch', abortableFetch(null))
    const pending = api.get('/slow', undefined, { timeout: 500 }).catch((err) => err)
    await vi.advanceTimersByTimeAsync(501)
    const err = await pending
    expect(err.name).toBe('ApiError')
    expect(err.status).toBe(0)
    expect(err.message).toBe('请求超时，请重试')
  })

  it('外部 signal 取消时抛带 aborted 标记的 ApiError(0)', async () => {
    const { api } = await loadClient()
    vi.stubGlobal('fetch', abortableFetch(null))
    const controller = new AbortController()
    const pending = api.get('/x', undefined, { signal: controller.signal }).catch((err) => err)
    controller.abort()
    const err = await pending
    expect(err.name).toBe('ApiError')
    expect(err.status).toBe(0)
    expect(err.aborted).toBe(true)
  })

  it('保留 api.get(path, query) 两参签名并拼接查询串', async () => {
    const { api } = await loadClient()
    const fetchMock = vi.fn(async () => makeResponse(200, { items: [] }))
    vi.stubGlobal('fetch', fetchMock)
    const data = await api.get('/docs', { page: 2, tag: '', q: 'go' })
    expect(data).toEqual({ items: [] })
    const url = String(fetchMock.mock.calls[0][0])
    expect(url).toContain('/api/docs?')
    expect(url).toContain('page=2')
    expect(url).toContain('q=go')
    expect(url).not.toContain('tag=')
  })

  it('非 401 错误保留服务端错误文案与状态码', async () => {
    const { api } = await loadClient()
    vi.stubGlobal('fetch', vi.fn(async () => makeResponse(404, { error: '文章不存在' })))
    await expect(api.get('/docs/999')).rejects.toMatchObject({
      name: 'ApiError',
      status: 404,
      message: '文章不存在'
    })
    expect(unauthorizedEvents).toEqual([])
  })
})
