import { describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { api } from '../api/client'
import { usePagedResources } from './usePagedResources'

vi.mock('../api/client', () => ({ api: { get: vi.fn() } }))

describe('分页切换', () => {
  it('保留当前列表，忽略迟到的上一页响应', async () => {
    const page = ref(1)
    const list = usePagedResources('/reading', page, 1, vi.fn())
    api.get.mockResolvedValueOnce({ items: ['第一条'], total: 3 })
    await list.load()
    let finish
    api.get.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    page.value = 2
    const old = list.load()
    expect(list.items.value).toEqual(['第一条'])
    expect(list.loading.value).toBe(true)
    api.get.mockResolvedValueOnce({ items: ['第三条'], total: 3 })
    page.value = 3
    await list.load()
    finish({ items: ['第二条'], total: 2 })
    await old
    expect(list.items.value).toEqual(['第三条'])
    expect(list.total.value).toBe(3)
    expect(list.loading.value).toBe(false)
  })

  it('数据减少时直接回到最后一个有效页', async () => {
    const changePage = vi.fn()
    const list = usePagedResources('/reports', ref(5), 20, changePage)
    api.get.mockResolvedValueOnce({ items: [], total: 25 })
    await list.load()
    expect(changePage).toHaveBeenCalledWith(2)
  })
})
