// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import StoragePanel from './StoragePanel.vue'

// 迁移卡片的可见性与可用性由「当前存储是否已切到七牛」决定：
// 没切到七牛时按钮禁用并给出提示，切到七牛后按钮可用。
const STORAGE_QINIU = {
  provider: 'qiniu',
  active: 'qiniu',
  source: 'database',
  configured: true,
  hasAccessKey: true,
  hasSecretKey: true,
  qiniuBucket: 'b',
  qiniuDomain: 'https://cdn.example.com',
  qiniuRegion: 'z0',
  qiniuPrefix: 'folio',
  localUploadDir: '/data/uploads'
}
const STORAGE_LOCAL = { ...STORAGE_QINIU, provider: 'local', active: 'local', configured: false }

function jsonResponse(payload) {
  return {
    ok: true,
    status: 200,
    headers: { get: () => 'application/json' },
    json: async () => payload
  }
}

async function flush() {
  for (let i = 0; i < 6; i += 1) {
    await nextTick()
    await Promise.resolve()
  }
}

function mountPanel() {
  const host = document.createElement('div')
  document.body.appendChild(host)
  const app = createApp(StoragePanel)
  app.mount(host)
  return { host, app }
}

function stubFetch(storage) {
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url) => {
      const u = String(url)
      if (u.includes('/admin/storage/migrate/status')) {
        return jsonResponse({ job: { running: false, total: 0, done: 0, failed: 0, migrated: 0 } })
      }
      if (u.includes('/admin/storage')) {
        return jsonResponse({ storage })
      }
      return jsonResponse({})
    })
  )
}

beforeEach(() => {
  document.body.innerHTML = ''
})

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('StoragePanel 迁移卡片', () => {
  it('未切到七牛时迁移按钮禁用并提示', async () => {
    stubFetch(STORAGE_LOCAL)
    const { host, app } = mountPanel()
    await flush()
    const btn = [...host.querySelectorAll('button')].find((b) => b.textContent.includes('开始迁移'))
    expect(btn).toBeTruthy()
    expect(btn.disabled).toBe(true)
    expect(host.textContent).toContain('迁移才会可用')
    app.unmount()
  })

  it('已切到七牛时迁移按钮可用', async () => {
    stubFetch(STORAGE_QINIU)
    const { host, app } = mountPanel()
    await flush()
    const btn = [...host.querySelectorAll('button')].find((b) => b.textContent.includes('开始迁移'))
    expect(btn).toBeTruthy()
    expect(btn.disabled).toBe(false)
    app.unmount()
  })
})
