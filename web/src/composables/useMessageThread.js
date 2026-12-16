import { nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api/client'
import { auth, refreshInbox } from '../stores/auth'
import { toastError } from '../stores/toast'
import { useGuardedAsync } from './useRequest'
import { createFailureGate, mergeMessagesById, isManualLoad } from '../utils/messages'

// 私信会话与当前对话：会话列表、历史分页、发送文字与用户搜索。
// 请求竞态与轮询失败门控沿用原实现，页面只负责路由 tab 与生命周期串联。
export function useMessageThread(withUser) {
  const router = useRouter()

  const conversations = ref([])
  const messages = ref([])
  const hasMore = ref(false)
  const loadingOlder = ref(false)
  const peer = ref(null)
  const draft = ref('')
  const sending = ref(false)
  const loadingConv = ref(true)
  const loadingThread = ref(false)
  const threadBody = ref(null)
  const userQuery = ref('')
  const userResults = ref([])
  const searchingUsers = ref(false)

  let searchTimer = null

  // 竞态守卫：切人/切筛选/轮询交叠时，旧响应不得覆盖新状态，同时在途请求统一 abort。
  const threadGuard = useGuardedAsync()
  const olderGuard = useGuardedAsync()
  const convGuard = useGuardedAsync()
  // 轮询连续失败的门控：只在故障首次出现时提示一次，恢复后重新计数。
  const threadPollGate = createFailureGate()
  // 最近一次 loadThread 的 auto 标志：manual 请求被轮询接管（stale）时据此收尾加载态。
  let threadLatestAuto = false

  // loadConversations 加载私信会话列表。
  async function loadConversations() {
    const { stale, value: data, error: err } = await convGuard.run(({ signal }) =>
      api.get('/messages/conversations', null, { signal })
    )
    if (stale) return
    loadingConv.value = false
    if (err) {
      /* 静默保数据：未登录由路由拦截，轮询失败保留旧列表 */
      return
    }
    conversations.value = data.items
  }

  // abortThreadRequests 取消尚未完成的会话与消息请求。
  function abortThreadRequests() {
    threadGuard.abort()
    olderGuard.abort()
    loadingThread.value = false
    loadingOlder.value = false
  }

  // clearThreadView 清空当前会话视图状态。
  function clearThreadView() {
    abortThreadRequests()
    peer.value = null
    messages.value = []
    hasMore.value = false
  }

  // loadThread 加载与指定用户的私信消息。
  async function loadThread(auto = false) {
    // 调用方只应传布尔；归一化防御模板误绑事件对象时 event 恒真误判为轮询。
    auto = auto === true
    if (!withUser.value) {
      clearThreadView()
      return
    }
    const el = threadBody.value
    const atBottom = !el || el.scrollHeight - el.scrollTop - el.clientHeight < 90
    const user = withUser.value
    if (!auto) loadingThread.value = true
    threadLatestAuto = auto
    const { stale, value: data, error: err } = await threadGuard.run(({ signal }) =>
      api.get(`/messages/with/${user}`, null, { signal })
    )
    if (stale) {
      // 被更新的请求接管：同为手动加载时加载态归它清；
      // 接管方是轮询（不会动这个标志）才在此兜底，避免加载态悬挂。
      if (!auto && threadLatestAuto !== auto) loadingThread.value = false
      return
    }
    if (!auto) loadingThread.value = false
    if (err) {
      // 清屏判定与提示门控：仅手动加载失败清空重开；
      // 轮询/WS 触发的刷新失败保留 peer/messages，连续故障只弹首次提示。
      if (!isManualLoad(auto)) {
        if (threadPollGate.onFailure()) toastError(err)
        return
      }
      toastError(err)
      peer.value = null
      messages.value = []
      hasMore.value = false
      return
    }
    threadPollGate.onSuccess()
    peer.value = data.peer
    if (auto && messages.value.length) {
      // 增量合并按 message.id 判重（服务端为准、不丢已渲染条目），WS 刷新与 10 秒轮询交叠也不双份。
      messages.value = mergeMessagesById(messages.value, data.items)
    } else {
      messages.value = data.items
      hasMore.value = Boolean(data.hasMore)
    }
    if (!auto || atBottom) {
      await nextTick()
      scrollBottom()
    }
    const current = conversations.value.find((item) => item.user.username === withUser.value)
    if (current) current.unread = 0
    await Promise.all([loadConversations(), refreshInbox()])
  }

  // loadOlder 加载更早的私信记录。
  async function loadOlder() {
    if (!peer.value || loadingOlder.value || !messages.value.length || !hasMore.value) return
    const el = threadBody.value
    const previousHeight = el?.scrollHeight || 0
    const previousTop = el?.scrollTop || 0
    const user = peer.value.username
    loadingOlder.value = true
    const { stale, value: data, error: err } = await olderGuard.run(({ signal }) =>
      api.get(`/messages/with/${user}`, { before: messages.value[0].id }, { signal })
    )
    loadingOlder.value = false
    // 守卫之外再核对会话对象：切人后旧的分页响应不能拼进新会话。
    if (stale || user !== withUser.value) return
    if (err) {
      toastError(err)
      return
    }
    messages.value = mergeMessagesById(data.items, messages.value)
    hasMore.value = Boolean(data.hasMore)
    await nextTick()
    if (el) el.scrollTop = previousTop + (el.scrollHeight - previousHeight)
  }

  // scrollBottom 将消息列表滚动到底部。
  function scrollBottom() {
    const el = threadBody.value
    if (el) el.scrollTop = el.scrollHeight
  }

  // send 发送文本私信并追加到当前会话。
  async function send() {
    const text = draft.value.trim()
    if (!text || !peer.value || sending.value) return
    sending.value = true
    try {
      await api.post(`/messages/with/${peer.value.username}`, { content: text })
      draft.value = ''
      await loadThread()
    } catch (err) {
      toastError(err)
    } finally {
      sending.value = false
    }
  }

  // selectPeer 选择私信对象并加载会话。
  function selectPeer(username) {
    userResults.value = []
    userQuery.value = ''
    router.push({ name: 'messages', query: { tab: 'messages', with: username } })
  }

  // onSearchInput 搜索可发起私信的用户。
  function onSearchInput() {
    window.clearTimeout(searchTimer)
    const q = userQuery.value.trim()
    if (!q) {
      userResults.value = []
      return
    }
    searchTimer = window.setTimeout(async () => {
      searchingUsers.value = true
      try {
        const data = await api.get('/users', { q })
        userResults.value = data.items
      } catch {
        /* ignore */
      } finally {
        searchingUsers.value = false
      }
    }, 250)
  }

  watch(userQuery, onSearchInput)

  onBeforeUnmount(() => {
    if (searchTimer) window.clearTimeout(searchTimer)
  })

  return {
    auth,
    conversations,
    messages,
    hasMore,
    loadingOlder,
    peer,
    draft,
    sending,
    loadingConv,
    loadingThread,
    threadBody,
    userQuery,
    userResults,
    searchingUsers,
    loadConversations,
    loadThread,
    loadOlder,
    send,
    selectPeer,
    abortThreadRequests,
    clearThreadView
  }
}
