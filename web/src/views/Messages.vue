<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import { auth, refreshInbox } from '../stores/auth'
import { toast, toastError } from '../stores/toast'
import { timeAgo, shortDate } from '../utils/format'
import UserAvatar from '../components/UserAvatar.vue'
import EmptyState from '../components/EmptyState.vue'
import Icon from '../components/Icon.vue'
import { usePageMeta } from '../composables/usePageMeta'
import { realtimeConnected } from '../composables/useRealtime'
import { useGuardedAsync } from '../composables/useRequest'
import {
  createClickOutsideHandler,
  createFailureGate,
  mergeMessagesById,
  isManualLoad,
  isModerationNotification,
  notificationIcon,
  notificationTarget,
  notificationText
} from '../utils/messages'
import '../styles/pages/messages.css'
import '../styles/pages/admin.css'
import '../styles/pages/ask.css'

const route = useRoute()
const router = useRouter()

usePageMeta(() => ({ title: '消息', description: '知微私信与通知', noindex: true }))

const tab = computed(() => (route.query.tab === 'notifications' ? 'notifications' : 'messages'))
const withUser = computed(() => String(route.query.with || ''))
// 审核通知的去向按角色分叉：staff 回后台审核队列，作者侧只看到结果文案。
const staff = computed(() => ['super_admin', 'admin'].includes(auth.user?.role))

const conversations = ref([])
const notifications = ref([])
const notices = ref([])
const notifUnread = ref(0)
const noticeUnread = ref(0)
const notifCounts = ref({})
const notifFilter = ref('all')
const notifUnreadOnly = ref(false)
const notifLoading = ref(false)
const notifFilters = [
  { key: 'all', label: '全部' },
  { key: 'comment', label: '评论' },
  { key: 'like', label: '点赞' },
  { key: 'follow', label: '关注' },
  { key: 'mention', label: '提及' },
  { key: 'moderation', label: '审核' },
  { key: 'access_request', label: '阅读申请' },
  { key: 'access_result', label: '申请结果' }
]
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
const composeTextarea = ref(null)
const emojiOpen = ref(false)
const imageInput = ref(null)
const uploadingImage = ref(false)
// 连接状态来自 App 级单例（useRealtime），本页不再自建 socket。
const wsConnected = realtimeConnected
const emojis = ['😀', '😄', '🙂', '😉', '😍', '🤔', '😎', '😢', '😡', '👍', '👏', '🙏', '🎉', '❤️', '🔥', '✨', '🌱', '☕', '📚', '💡', '✅', '👀', '😅', '🤝']

let pollTimer = null
let searchTimer = null

// 竞态守卫：切人/切筛选/轮询交叠时，旧响应不得覆盖新状态，同时在途请求统一 abort。
const threadGuard = useGuardedAsync()
const olderGuard = useGuardedAsync()
const convGuard = useGuardedAsync()
const notifGuard = useGuardedAsync()
// 轮询连续失败的门控：只在故障首次出现时提示一次，恢复后重新计数。
const threadPollGate = createFailureGate()
const notifPollGate = createFailureGate()
// 最近一次 loadThread 的 auto 标志：manual 请求被轮询接管（stale）时据此收尾加载态。
let threadLatestAuto = false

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

async function loadThread(auto = false) {
  // 调用方只应传布尔；归一化防御模板误绑事件对象时 event 恒真误判为轮询。
  auto = auto === true
  if (!withUser.value) {
    threadGuard.abort()
    peer.value = null
    messages.value = []
    hasMore.value = false
    loadingThread.value = false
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
    // 清屏判定（审计高4）与提示门控：仅手动加载失败清空重开；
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

async function loadNotifications(auto = false) {
  auto = auto === true
  notifLoading.value = true
  const { stale, value: data, error: err } = await notifGuard.run(({ signal }) =>
    api.get('/notifications', {
      type: notifFilter.value === 'all' ? undefined : notifFilter.value,
      unread: notifUnreadOnly.value ? '1' : undefined
    }, { signal })
  )
  if (stale) return
  notifLoading.value = false
  if (err) {
    // 轮询失败静默保数据（notifications/notices 不动），连续故障只弹首次；手动操作照常提示。
    if (isManualLoad(auto)) {
      toastError(err)
    } else if (notifPollGate.onFailure()) {
      toastError(err)
    }
    return
  }
  notifPollGate.onSuccess()
  notifications.value = data.items || []
  notices.value = data.notices || []
  notifCounts.value = data.counts || {}
  noticeUnread.value = data.noticeUnread || 0
  notifUnread.value = (data.unread || 0) + noticeUnread.value
}

function setNotifFilter(key) {
  if (notifFilter.value === key) return
  notifFilter.value = key
  loadNotifications()
}

async function markNotificationRead(item) {
  if (item.read) return
  item.read = true
  notifUnread.value = Math.max(0, notifUnread.value - 1)
  try {
    const data = await api.post(`/notifications/${item.id}/read`)
    if (typeof data.unread === 'number') {
      notifUnread.value = data.unread + noticeUnread.value
    }
    await refreshInbox()
  } catch {
    item.read = false
    notifUnread.value += 1
  }
}

async function markAllNotificationsRead() {
  try {
    const hasUnreadNotice = notices.value.some((notice) => !notice.read)
    await Promise.all([
      api.post('/notifications/read'),
      hasUnreadNotice ? api.post('/notices/read') : Promise.resolve()
    ])
    notifications.value = notifications.value.map((item) => ({ ...item, read: true }))
    notices.value = notices.value.map((item) => ({ ...item, read: true }))
    notifUnread.value = 0
    noticeUnread.value = 0
    await refreshInbox()
    toast('通知已全部标为已读')
  } catch (err) {
    toastError(err)
  }
}

function scrollBottom() {
  const el = threadBody.value
  if (el) el.scrollTop = el.scrollHeight
}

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

function insertEmoji(emoji) {
  const el = composeTextarea.value
  if (!el) {
    draft.value += emoji
    emojiOpen.value = false
    return
  }
  const start = el.selectionStart ?? draft.value.length
  const end = el.selectionEnd ?? start
  draft.value = draft.value.slice(0, start) + emoji + draft.value.slice(end)
  emojiOpen.value = false
  nextTick(() => {
    el.focus()
    const pos = start + emoji.length
    el.setSelectionRange(pos, pos)
  })
}

// 表情面板外点/Esc 收起：文档级监听常驻，面板未开时处理器直接返回；
// 触发按钮与面板都在 .compose-emoji-wrap 内，closest 命中不收起，
// 不会误伤 insertEmoji 的 textarea 焦点恢复。
const onDocClick = createClickOutsideHandler({
  selector: '.compose-emoji-wrap',
  isActive: () => emojiOpen.value,
  close: () => {
    emojiOpen.value = false
  }
})
function onDocKeydown(event) {
  if (event.key === 'Escape' && emojiOpen.value) emojiOpen.value = false
}

function onImagePick(event) {
  const file = (event.target.files || [])[0]
  event.target.value = ''
  if (file) sendImage(file)
}

async function sendImage(file) {
  if (!peer.value || uploadingImage.value) return
  if (!file.type.startsWith('image/')) {
    toast('只能发送图片文件')
    return
  }
  uploadingImage.value = true
  try {
    const image = await api.uploadImage(file)
    await api.post(`/messages/with/${peer.value.username}`, {
      type: 'image',
      imageURL: image.url,
      content: draft.value.trim()
    })
    draft.value = ''
    await loadThread()
  } catch (err) {
    toastError(err)
  } finally {
    uploadingImage.value = false
  }
}

function handleRealtimeMessage(message) {
  const me = auth.user?.id
  if (!me || (message.senderID !== me && message.receiverID !== me)) return
  if (tab.value === 'messages' && withUser.value && peer.value) {
    const inThread = message.senderID === peer.value.id || message.receiverID === peer.value.id
    if (inThread) {
      loadThread(true)
      return
    }
  }
  loadConversations()
  refreshInbox()
}

function onRealtimeEvent(event) {
  const data = event.detail || {}
  if (data.type === 'message' && data.message) handleRealtimeMessage(data.message)
}

function selectPeer(username) {
  userResults.value = []
  userQuery.value = ''
  router.push({ name: 'messages', query: { tab: 'messages', with: username } })
}

function switchTab(value) {
  if (value === tab.value) return
  if (value === 'notifications') router.push({ name: 'messages', query: { tab: 'notifications' } })
  else router.push({ name: 'messages', query: withUser.value ? { tab: 'messages', with: withUser.value } : { tab: 'messages' } })
}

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

function notifLink(item) {
  // 无目标（作者侧审核通知）时回退到当前通知页，避免生成 /u/undefined 这类死链。
  return notificationTarget(item, { staff: staff.value }) || '/messages?tab=notifications'
}

function notifText(item) {
  return notificationText(item)
}

function notifIcon(item) {
  return notificationIcon(item)
}

// 审核通知是纯文本结果，不展示 actor 头像与「评论了…」模板。
function isResultNotice(item) {
  return isModerationNotification(item)
}

watch(
  () => [route.query.tab, route.query.with],
  () => {
    if (tab.value === 'notifications') {
      // 切 tab 弃掉私信在途请求并收尾加载态，旧响应不得再回写会话。
      threadGuard.abort()
      olderGuard.abort()
      loadingThread.value = false
      loadingOlder.value = false
      loadNotifications()
    } else {
      loadThread()
      loadConversations()
    }
  },
  { immediate: true }
)

watch(userQuery, onSearchInput)

onMounted(async () => {
  await refreshInbox()
  await loadConversations()
  // 没有私信、只有通知时，默认进入通知页；有私信则保持默认私信
  if (
    !route.query.tab &&
    !withUser.value &&
    conversations.value.length === 0 &&
    (auth.unread.notifications > 0 || auth.unread.notices > 0)
  ) {
    await router.replace({ path: '/messages', query: { tab: 'notifications' } })
  }
  window.addEventListener('folio:ws', onRealtimeEvent)
  document.addEventListener('click', onDocClick)
  document.addEventListener('keydown', onDocKeydown)
  pollTimer = window.setInterval(() => {
    if (document.visibilityState === 'hidden') return
    if (tab.value === 'messages') {
      loadConversations()
      if (withUser.value) loadThread(true)
    } else {
      loadNotifications(true)
    }
  }, 10000)
})

onBeforeUnmount(() => {
  window.removeEventListener('folio:ws', onRealtimeEvent)
  document.removeEventListener('click', onDocClick)
  document.removeEventListener('keydown', onDocKeydown)
  if (pollTimer) window.clearInterval(pollTimer)
  if (searchTimer) window.clearTimeout(searchTimer)
})
</script>

<template>
  <div class="page messages-page">
    <header class="page-hero container">
      <span class="eyebrow">连接</span>
      <div class="page-hero-row">
        <div>
          <h1>消息</h1>
          <p class="page-lede">私信与通知。没有已读回执，也没有“正在输入”。</p>
        </div>
      </div>
    </header>

    <div class="container">
      <div class="tabs">
        <button type="button" :class="{ active: tab === 'messages' }" @click="switchTab('messages')">私信</button>
        <button type="button" :class="{ active: tab === 'notifications' }" @click="switchTab('notifications')">
          通知
          <span v-if="notifUnread" class="tab-badge">{{ notifUnread }}</span>
        </button>
      </div>

      <div
        class="messages-layout"
        :class="{ 'has-peer': peer && tab === 'messages', 'messages-layout--single': tab === 'notifications' }"
      >
        <aside v-if="tab === 'messages'" class="conv-panel">
          <div class="conv-search">
            <Icon name="search" :size="16" />
            <input v-model="userQuery" type="search" placeholder="搜索用户，发起私信" />
            <div v-if="userQuery" class="user-results">
              <p v-if="searchingUsers" class="hint">搜索中…</p>
              <template v-else>
                <button
                  v-for="user in userResults"
                  :key="user.id"
                  type="button"
                  class="user-result"
                  @click="selectPeer(user.username)"
                >
                  <UserAvatar :username="user.username" :nickname="user.nickname" :size="28" />
                  <span>
                    <strong>{{ user.nickname }}</strong>
                    <span>@{{ user.username }}</span>
                  </span>
                </button>
                <p v-if="!userResults.length" class="hint">没有找到这位读者。</p>
              </template>
            </div>
          </div>

          <div class="conv-list">
            <p v-if="loadingConv" class="muted hint conv-loading">正在加载会话…</p>
            <p v-else-if="!conversations.length" class="muted hint conv-loading">还没有会话。搜索一位读者，发第一条消息吧。</p>
            <button
              v-for="item in conversations"
              :key="item.user.id"
              type="button"
              class="conv-item"
              :class="{ active: item.user.username === withUser }"
              @click="selectPeer(item.user.username)"
            >
              <UserAvatar :username="item.user.username" :nickname="item.user.nickname" :size="42" />
              <span class="conv-main">
                <span class="conv-top">
                  <strong>{{ item.user.nickname }}</strong>
                  <time>{{ timeAgo(item.lastAt) }}</time>
                </span>
                <span class="conv-bottom">
                  <span class="conv-last">{{ item.lastMessage }}</span>
                  <span v-if="item.unread" class="conv-unread">{{ item.unread }}</span>
                </span>
              </span>
            </button>
          </div>
        </aside>

        <section class="thread-panel">
          <template v-if="tab === 'messages'">
            <template v-if="peer">
              <header class="thread-head">
                <button
                  class="icon-btn thread-back"
                  type="button"
                  aria-label="返回会话列表"
                  @click="router.push({ name: 'messages', query: { tab: 'messages' } })"
                >
                  <Icon name="arrowLeft" :size="18" />
                </button>
                <RouterLink :to="`/u/${peer.username}`" class="thread-peer">
                  <UserAvatar :username="peer.username" :nickname="peer.nickname" :size="38" />
                  <span>
                    <strong>{{ peer.nickname }}</strong>
                    <span>@{{ peer.username }}</span>
                  </span>
                </RouterLink>
              </header>

              <div ref="threadBody" class="thread-body">
                <div v-if="hasMore && !loadingThread" class="load-older">
                  <button class="btn btn-ghost btn-sm" type="button" :disabled="loadingOlder" @click="loadOlder">
                    {{ loadingOlder ? '加载中…' : '加载更早的消息' }}
                  </button>
                </div>
                <p v-if="loadingThread" class="muted loading-line">正在取回对话…</p>
                <p v-else-if="!messages.length" class="empty-inline">还没有消息，先说声你好吧。</p>
                <div
                  v-for="message in messages"
                  :key="message.id"
                  class="message"
                  :class="{ mine: message.senderID === auth.user?.id }"
                >
                  <div v-if="message.type === 'image'" class="message-image">
                    <a :href="message.imageURL" target="_blank" rel="noopener">
                      <img :src="message.imageURL" :alt="message.content || '图片消息'" loading="lazy" />
                    </a>
                  </div>
                  <div v-if="message.content" class="message-bubble">{{ message.content }}</div>
                  <span class="message-time">{{ timeAgo(message.createdAt) }}</span>
                </div>
              </div>

              <form class="thread-compose" @submit.prevent="send">
                <div class="thread-compose-tools">
                  <div class="compose-emoji-wrap">
                    <button
                      class="compose-tool"
                      type="button"
                      title="表情"
                      :aria-expanded="emojiOpen ? 'true' : 'false'"
                      @click="emojiOpen = !emojiOpen"
                    >😊</button>
                    <div v-if="emojiOpen" class="emoji-panel">
                      <button v-for="emoji in emojis" :key="emoji" type="button" @click="insertEmoji(emoji)">{{ emoji }}</button>
                    </div>
                  </div>
                  <button class="compose-tool" type="button" title="发送图片" :disabled="uploadingImage" @click="imageInput?.click()">
                    <Icon name="image" :size="16" />
                    {{ uploadingImage ? '上传中…' : '图片' }}
                  </button>
                  <span class="compose-status" :class="{ online: wsConnected }">
                    {{ wsConnected ? '实时连接' : '每 10 秒同步' }}
                  </span>
                </div>
                <textarea
                  ref="composeTextarea"
                  v-model="draft"
                  rows="2"
                  maxlength="1000"
                  placeholder="写一条私信…（Enter 发送，Shift + Enter 换行）"
                  @keydown.enter.exact.prevent="send"
                ></textarea>
                <div class="thread-compose-foot">
                  <span class="hint">{{ draft.length }} / 1000 · 支持图片和表情</span>
                  <button class="btn btn-primary btn-sm" type="submit" :disabled="sending || uploadingImage">
                    <Icon name="send" :size="15" />
                    {{ sending ? '发送中…' : '发送' }}
                  </button>
                </div>
                <input ref="imageInput" class="hidden-file" type="file" accept="image/jpeg,image/png,image/gif,image/webp" @change="onImagePick" />
              </form>
            </template>
            <EmptyState v-else icon="message" title="选择一段对话" description="从左侧选择会话，或搜索用户开始新的私信。">
              <RouterLink to="/u/weijia" class="btn btn-ghost btn-sm">去主页逛逛</RouterLink>
            </EmptyState>
          </template>

          <template v-else>
            <header class="thread-head thread-head--simple">
              <strong>通知</strong>
              <button
                v-if="notifUnread > 0"
                class="text-link"
                type="button"
                @click="markAllNotificationsRead"
              >
                全部标为已读
              </button>
            </header>
            <div class="notif-filters">
              <div class="notif-filter-group">
                <button
                  v-for="filter in notifFilters"
                  :key="filter.key"
                  type="button"
                  class="notif-filter"
                  :class="{ active: notifFilter === filter.key }"
                  @click="setNotifFilter(filter.key)"
                >
                  {{ filter.label }}
                  <span v-if="notifCounts[filter.key]" class="notif-filter-count">{{ notifCounts[filter.key] }}</span>
                </button>
              </div>
              <label class="notif-unread-toggle">
                <input v-model="notifUnreadOnly" type="checkbox" @change="loadNotifications()" />
                只看未读
              </label>
            </div>
            <div class="notice-list">
              <article v-for="notice in notices" :key="notice.id" class="notice-item" :class="{ unread: !notice.read }">
                <header class="notice-head">
                  <span class="notice-tag">全站通知</span>
                  <strong>{{ notice.title }}</strong>
                  <time>{{ shortDate(notice.createdAt) }}</time>
                </header>
                <p>{{ notice.content }}</p>
                <div class="notice-foot">
                  <span>由 {{ notice.createdByName }} 发布</span>
                  <RouterLink v-if="notice.link?.startsWith('/')" :to="notice.link" class="text-link">查看详情</RouterLink>
                  <a v-else-if="notice.link" :href="notice.link" target="_blank" rel="noopener" class="text-link">查看详情</a>
                </div>
              </article>
            </div>

            <div class="notif-list">
              <p v-if="notifLoading" class="muted loading-line">正在加载通知…</p>
              <p v-else-if="!notifications.length && !notices.length" class="empty-inline">
                {{ notifUnreadOnly || notifFilter !== 'all' ? '没有符合条件的通知。' : '还没有新的通知。' }}
              </p>
              <RouterLink
                v-for="item in notifications"
                :key="item.id"
                :to="notifLink(item)"
                class="notif-item"
                :class="{ unread: !item.read, 'notif-item--result': isResultNotice(item) }"
                @click="markNotificationRead(item)"
              >
                <span v-if="isResultNotice(item)" class="notif-result-mark" aria-hidden="true">
                  <Icon name="check" :size="16" />
                </span>
                <UserAvatar v-else :username="item.actor.username" :nickname="item.actor.nickname" :size="38" />
                <span class="notif-main">
                  <span v-if="isResultNotice(item)" class="notif-line notif-line--result">{{ notifText(item) }}</span>
                  <span v-else class="notif-line">
                    <strong>{{ item.actor.nickname }}</strong>
                    {{ notifText(item) }}
                    <em v-if="item.docTitle">《{{ item.docTitle }}》</em>
                  </span>
                  <span v-if="item.content && !isResultNotice(item)" class="notif-excerpt">{{ item.content }}</span>
                  <span class="notif-time">{{ shortDate(item.createdAt) }}</span>
                </span>
                <Icon :name="notifIcon(item)" :size="16" class="notif-icon" />
              </RouterLink>
            </div>
          </template>
        </section>
      </div>
    </div>
  </div>
</template>
