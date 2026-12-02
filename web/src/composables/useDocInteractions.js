import { ref } from 'vue'
import { api } from '../api/client'
import { toast, toastError } from '../stores/toast'
import { guardBusy } from './useRequest'

// 文章/文档详情页共用的点赞、收藏交互：pending 期间重入直接丢弃（配合模板 :disabled 双保险），
// 成功后同步状态与计数，失败只 toast 不动本地状态（服务端 upsert 本身幂等）。
// 提交中切换路由到新文档时，旧响应按 id 比对丢弃，避免把上一篇的状态写进这一篇。
// liked/favorited 初始值由调用方在加载完成后用 setInteractions 写入接口 payload。
export function useDocInteractions(docRef, { requireLogin } = {}) {
  const liked = ref(false)
  const favorited = ref(false)
  const pendingLike = ref(false)
  const pendingFav = ref(false)

  function setInteractions(payload) {
    liked.value = Boolean(payload?.liked)
    favorited.value = Boolean(payload?.favorited)
  }

  function allowed() {
    return docRef.value?.id != null && (!requireLogin || requireLogin())
  }

  async function toggleLike() {
    if (!allowed() || pendingLike.value) return
    const id = docRef.value.id
    await guardBusy(pendingLike, async () => {
      try {
        const data = await api.post(`/docs/${id}/like`)
        if (docRef.value?.id !== id) return
        liked.value = data.liked
        docRef.value.likeCount = data.likeCount
      } catch (err) {
        toastError(err)
      }
    })
  }

  async function toggleFavorite() {
    if (!allowed() || pendingFav.value) return
    const id = docRef.value.id
    await guardBusy(pendingFav, async () => {
      try {
        const data = await api.post(`/docs/${id}/favorite`)
        if (docRef.value?.id !== id) return
        favorited.value = data.favorited
        docRef.value.favoriteCount = data.favoriteCount
        toast(data.favorited ? '已收藏，可在「我的」中查看' : '已取消收藏')
      } catch (err) {
        toastError(err)
      }
    })
  }

  return { liked, favorited, pendingLike, pendingFav, setInteractions, toggleLike, toggleFavorite }
}
