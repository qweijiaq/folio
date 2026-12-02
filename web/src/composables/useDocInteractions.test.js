import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { api } from '../api/client'
import { toast, toastError } from '../stores/toast'
import { useDocInteractions } from './useDocInteractions'

vi.mock('../api/client', () => ({ api: { post: vi.fn() } }))
vi.mock('../stores/toast', () => ({ toast: vi.fn(), toastError: vi.fn() }))

function makeDoc(overrides = {}) {
  return ref({ id: 7, likeCount: 3, favoriteCount: 1, ...overrides })
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('useDocInteractions', () => {
  it('点赞提交中重入只发一次请求，成功后同步状态与计数', async () => {
    const doc = makeDoc()
    const { liked, pendingLike, toggleLike } = useDocInteractions(doc)
    let release
    api.post.mockImplementation(
      () =>
        new Promise((resolve) => {
          release = () => resolve({ liked: true, likeCount: 4 })
        })
    )
    const first = toggleLike()
    expect(pendingLike.value).toBe(true)
    await toggleLike() // 重入被丢弃
    release()
    await first
    expect(api.post).toHaveBeenCalledTimes(1)
    expect(api.post).toHaveBeenCalledWith('/docs/7/like')
    expect(liked.value).toBe(true)
    expect(doc.value.likeCount).toBe(4)
    expect(pendingLike.value).toBe(false)
  })

  it('点赞失败不翻转状态，走 toastError 且复位 pending', async () => {
    const doc = makeDoc()
    const { liked, pendingLike, toggleLike } = useDocInteractions(doc)
    const boom = new Error('boom')
    api.post.mockRejectedValue(boom)
    await toggleLike()
    expect(liked.value).toBe(false)
    expect(doc.value.likeCount).toBe(3)
    expect(toastError).toHaveBeenCalledWith(boom)
    expect(pendingLike.value).toBe(false)
  })

  it('收藏成功更新计数并统一中文 toast，取消收藏换文案', async () => {
    const doc = makeDoc()
    const { favorited, toggleFavorite } = useDocInteractions(doc)
    api.post.mockResolvedValue({ favorited: true, favoriteCount: 2 })
    await toggleFavorite()
    expect(api.post).toHaveBeenCalledWith('/docs/7/favorite')
    expect(favorited.value).toBe(true)
    expect(doc.value.favoriteCount).toBe(2)
    expect(toast).toHaveBeenCalledWith('已收藏，可在「我的」中查看')

    api.post.mockResolvedValue({ favorited: false, favoriteCount: 1 })
    await toggleFavorite()
    expect(favorited.value).toBe(false)
    expect(toast).toHaveBeenLastCalledWith('已取消收藏')
  })

  it('requireLogin 拒绝时不发请求', async () => {
    const doc = makeDoc()
    const requireLogin = vi.fn(() => false)
    const { toggleLike, toggleFavorite } = useDocInteractions(doc, { requireLogin })
    await toggleLike()
    await toggleFavorite()
    expect(requireLogin).toHaveBeenCalledTimes(2)
    expect(api.post).not.toHaveBeenCalled()
  })

  it('doc 为空时直接跳过', async () => {
    const doc = ref(null)
    const { pendingLike, toggleLike } = useDocInteractions(doc)
    await toggleLike()
    expect(api.post).not.toHaveBeenCalled()
    expect(pendingLike.value).toBe(false)
  })

  it('提交中切换文档后旧响应丢弃，不污染新文档状态', async () => {
    const doc = makeDoc()
    const { liked, favorited, toggleLike, toggleFavorite, setInteractions } = useDocInteractions(doc)
    let release
    api.post.mockImplementation(
      () =>
        new Promise((resolve) => {
          release = () => resolve({ liked: true, likeCount: 99, favorited: true, favoriteCount: 99 })
        })
    )
    const inflight = toggleLike()
    doc.value = { id: 8, likeCount: 0, favoriteCount: 0 }
    setInteractions({ liked: false, favorited: false })
    release()
    await inflight
    expect(liked.value).toBe(false)
    expect(doc.value.likeCount).toBe(0)

    const inflightFav = toggleFavorite()
    doc.value = { id: 9, likeCount: 0, favoriteCount: 0 }
    setInteractions({ liked: false, favorited: false })
    release()
    await inflightFav
    expect(favorited.value).toBe(false)
    expect(doc.value.favoriteCount).toBe(0)
  })

  it('切档后新文档按钮立即可点，旧档在途不误锁、不污染新档', async () => {
    const doc = makeDoc()
    const { pendingLike, toggleLike, setInteractions } = useDocInteractions(doc)
    const resolvers = []
    api.post.mockImplementation(
      () =>
        new Promise((resolve) => {
          resolvers.push(resolve)
        })
    )
    const first = toggleLike()
    doc.value = { id: 8, likeCount: 0, favoriteCount: 0 }
    setInteractions({ liked: false, favorited: false })
    expect(pendingLike.value).toBe(false) // 不被旧档 20s 在途误锁
    const second = toggleLike()
    expect(api.post).toHaveBeenCalledTimes(2)
    expect(api.post).toHaveBeenNthCalledWith(2, '/docs/8/like')
    resolvers[1]({ liked: true, likeCount: 1 })
    await second
    expect(pendingLike.value).toBe(false)
    resolvers[0]({ liked: true, likeCount: 99 })
    await first
    expect(doc.value.likeCount).toBe(1) // 旧响应落地不写新档
    expect(pendingLike.value).toBe(false)
  })

  it('A→B→A 回跳：旧 A 响应迟到既不覆盖新状态，也不误清新一轮 pending', async () => {
    const doc = makeDoc()
    const { liked, pendingLike, toggleLike, setInteractions } = useDocInteractions(doc)
    const resolvers = []
    api.post.mockImplementation(
      () =>
        new Promise((resolve) => {
          resolvers.push(resolve)
        })
    )
    const first = toggleLike() // A 在途
    doc.value = { id: 8, likeCount: 0, favoriteCount: 0 }
    setInteractions({ liked: false, favorited: false }) // B
    doc.value = { id: 7, likeCount: 3, favoriteCount: 1 }
    setInteractions({ liked: false, favorited: false }) // 回到 A，新 GET 落地
    expect(pendingLike.value).toBe(false) // 旧 A 请求不锁回跳后的 A
    const second = toggleLike() // 新 A 请求应放行
    expect(api.post).toHaveBeenCalledTimes(2)
    resolvers[0]({ liked: true, likeCount: 99 }) // 旧 A 响应迟到
    await first
    expect(liked.value).toBe(false) // 不覆盖新 GET 的值
    expect(doc.value.likeCount).toBe(3)
    expect(pendingLike.value).toBe(true) // 旧 finally 不误清新请求的锁
    resolvers[1]({ liked: true, likeCount: 4 })
    await second
    expect(liked.value).toBe(true)
    expect(doc.value.likeCount).toBe(4)
    expect(pendingLike.value).toBe(false)
  })
})
