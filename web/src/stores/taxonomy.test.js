import { beforeEach, describe, expect, it, vi } from 'vitest'

// taxonomy 是模块级缓存：每个用例 resetModules + doMock 重新装配一份干净的 store 与 api。
let get
let taxonomy

beforeEach(async () => {
  vi.resetModules()
  get = vi.fn(async (path, params) => ({
    items: path === '/categories' ? [{ id: 1, name: '技术', count: 3 }] : [{ name: '前端', count: 2 }],
    params: params || null
  }))
  vi.doMock('../api/client', () => ({ api: { get } }))
  taxonomy = await import('./taxonomy.js')
})

describe('taxonomy.loadCategories', () => {
  it('命中缓存不重复发请求', async () => {
    const first = await taxonomy.loadCategories()
    const second = await taxonomy.loadCategories()
    expect(get).toHaveBeenCalledTimes(1)
    expect(second).toEqual(first)
    expect(taxonomy.categories.value).toEqual([{ id: 1, name: '技术', count: 3 }])
  })

  it('并发只发一次（in-flight 去重）', async () => {
    const [a, b] = await Promise.all([taxonomy.loadCategories(), taxonomy.loadCategories()])
    expect(get).toHaveBeenCalledTimes(1)
    expect(a).toEqual(b)
  })

  it('invalidate 后重取', async () => {
    await taxonomy.loadCategories()
    taxonomy.invalidate()
    await taxonomy.loadCategories()
    expect(get).toHaveBeenCalledTimes(2)
  })
})

describe('taxonomy.loadTags', () => {
  it('按 kind 分桶缓存，不同 kind 各发一次、同 kind 命中', async () => {
    await taxonomy.loadTags(false, 'article')
    await taxonomy.loadTags(false, 'article')
    await taxonomy.loadTags(false, '')
    expect(get).toHaveBeenCalledTimes(2)
    expect(get).toHaveBeenNthCalledWith(1, '/tags', { kind: 'article' })
    expect(get).toHaveBeenNthCalledWith(2, '/tags', undefined)
  })

  it('tags 镜像最近一次加载的桶', async () => {
    await taxonomy.loadTags(false, 'article')
    expect(taxonomy.tags.value).toEqual([{ name: '前端', count: 2 }])
  })
})
