import { computed, ref, shallowRef } from 'vue'
import { api } from '../api/client'
import { toast, toastError } from '../stores/toast'

// 文章/文档详情页共用的点赞、收藏交互：pending 守卫按"文档代际"分代——
// 在途槽位记录请求发起时的 { id, gen }（gen 每次 setInteractions 自增，等价于 per-doc 加载序号，
// 因每次加载必伴随 setInteractions 且 gen 单调递增，同一文档二次访问必然拿到新 gen）。
// - 重入判定与模板 :disabled 只在 id+gen 仍匹配当前文档时生效：切到新文档立即可点，
//   不会被旧文档的在途请求（client 默认 20s 超时且切档不 abort）误锁；
// - 响应写回仍按 id 比对，另加 gen 比对：A→B→A 回跳后旧 A 响应不会覆盖新 GET 的状态；
// - finally 仅当槽位仍是本次请求对象时清零：旧请求落地不会误清刚置起的新锁，双击仍被挡住。
// 成功后同步状态与计数，失败只 toast 不动本地状态（服务端 upsert 本身幂等）。
// liked/favorited 初始值由调用方在加载完成后用 setInteractions 写入接口 payload。
export function useDocInteractions(docRef, { requireLogin } = {}) {
  const liked = ref(false)
  const favorited = ref(false)
  const gen = ref(0)
  // 在途请求槽位用 shallowRef：保持请求对象原样（不被 reactive 包 proxy），finally 才能按身份比对
  const likeReq = shallowRef(null)
  const favReq = shallowRef(null)

  // setInteractions 更新文档的点赞与收藏状态。
  function setInteractions(payload) {
    gen.value += 1
    liked.value = Boolean(payload?.liked)
    favorited.value = Boolean(payload?.favorited)
  }

  // allowed 判断当前用户是否已登录并可交互。
  function allowed() {
    return docRef.value?.id != null && (!requireLogin || requireLogin())
  }

  // 当前文档（id+gen 均匹配）是否有该动作在途
  function isPending(reqRef) {
    const req = reqRef.value
    return req !== null && req.id === docRef.value?.id && req.gen === gen.value
  }

  const pendingLike = computed(() => isPending(likeReq))
  const pendingFav = computed(() => isPending(favReq))

  // sameDoc 判断目标文档是否与当前文档一致。
  function sameDoc(req) {
    return req.id === docRef.value?.id && req.gen === gen.value
  }

  // toggleLike 切换文档点赞并同步计数。
  async function toggleLike() {
    if (!allowed() || isPending(likeReq)) return
    const req = { id: docRef.value.id, gen: gen.value }
    likeReq.value = req
    try {
      const data = await api.post(`/docs/${req.id}/like`)
      if (sameDoc(req)) {
        liked.value = data.liked
        docRef.value.likeCount = data.likeCount
      }
    } catch (err) {
      toastError(err)
    } finally {
      if (likeReq.value === req) likeReq.value = null
    }
  }

  // toggleFavorite 切换文档收藏状态。
  async function toggleFavorite() {
    if (!allowed() || isPending(favReq)) return
    const req = { id: docRef.value.id, gen: gen.value }
    favReq.value = req
    try {
      const data = await api.post(`/docs/${req.id}/favorite`)
      if (sameDoc(req)) {
        favorited.value = data.favorited
        toast(data.favorited ? '已收藏，可在「我的」中查看' : '已取消收藏')
      }
    } catch (err) {
      toastError(err)
    } finally {
      if (favReq.value === req) favReq.value = null
    }
  }

  return { liked, favorited, pendingLike, pendingFav, setInteractions, toggleLike, toggleFavorite }
}
