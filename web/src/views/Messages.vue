<script setup>
import { computed, onBeforeUnmount, onMounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { auth, refreshInbox } from '../stores/auth'
import { timeAgo, shortDate } from '../utils/format'
import TextField from '../components/TextField.vue'
import UserAvatar from '../components/UserAvatar.vue'
import EmptyState from '../components/EmptyState.vue'
import Icon from '../components/Icon.vue'
import { usePageMeta } from '../composables/usePageMeta'
import { useMessageThread } from '../composables/useMessageThread'
import { useNotificationsFeed } from '../composables/useNotificationsFeed'
import '../styles/pages/messages.css'
import '../styles/pages/admin.css'
import '../styles/pages/ask.css'

const route = useRoute()
const router = useRouter()

usePageMeta(() => ({ title: '消息', description: '知微私信与通知', noindex: true }))

const tab = computed(() => (route.query.tab === 'notifications' ? 'notifications' : 'messages'))
const withUser = computed(() => String(route.query.with || ''))

const {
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
} = useMessageThread(withUser)

const {
  notifications,
  notifUnread,
  notifCounts,
  notifFilter,
  notifUnreadOnly,
  notifLoading,
  notifFilters,
  loadNotifications,
  setNotifFilter,
  markNotificationRead,
  markAllNotificationsRead,
  notifLink,
  notifText,
  notifIcon,
  isResultNotice
} = useNotificationsFeed()

let pollTimer = null

function onComposeEnter(event) {
  if (event.isComposing || event.keyCode === 229) return
  event.preventDefault()
  send()
}

// handleRealtimeMessage 将实时私信事件合并到当前会话。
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

// onRealtimeEvent 分发消息页收到的实时事件。
function onRealtimeEvent(event) {
  const data = event.detail || {}
  if (data.type === 'message' && data.message) handleRealtimeMessage(data.message)
}

// switchTab 切换消息中心标签。
function switchTab(value) {
  if (value === tab.value) return
  if (value === 'notifications') router.push({ name: 'messages', query: { tab: 'notifications' } })
  else router.push({ name: 'messages', query: withUser.value ? { tab: 'messages', with: withUser.value } : { tab: 'messages' } })
}

watch(
  () => [route.query.tab, route.query.with],
  () => {
    if (tab.value === 'notifications') {
      // 切 tab 弃掉私信在途请求并收尾加载态，旧响应不得再回写会话。
      abortThreadRequests()
      loadNotifications()
    } else {
      loadThread()
      loadConversations()
    }
  },
  { immediate: true }
)

onMounted(async () => {
  await refreshInbox()
  await loadConversations()
  // 没有私信、只有通知时，默认进入通知页；有私信则保持默认私信
  if (
    !route.query.tab &&
    !withUser.value &&
    conversations.value.length === 0 &&
    (auth.unread.notifications > 0)
  ) {
    await router.replace({ path: '/messages', query: { tab: 'notifications' } })
  }
  window.addEventListener('folio:ws', onRealtimeEvent)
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
  if (pollTimer) window.clearInterval(pollTimer)
  clearThreadView()
})
</script>

<template>
  <div class="page messages-page">

    <div class="container">
      <header class="messages-heading">
        <h1>消息</h1>
        <div class="tabs">
        <button type="button" :aria-pressed="tab === 'messages'" :class="{ active: tab === 'messages' }" @click="switchTab('messages')">私信</button>
        <button type="button" :aria-pressed="tab === 'notifications'" :class="{ active: tab === 'notifications' }" @click="switchTab('notifications')">
          通知
          <span v-if="notifUnread" class="tab-badge">{{ notifUnread }}</span>
        </button>
        </div>
      </header>

      <div
        class="messages-layout"
        :class="{ 'has-peer': peer && tab === 'messages', 'messages-layout--single': tab === 'notifications' }"
      >
        <aside v-if="tab === 'messages'" class="conv-panel">
          <div class="conv-search">
            <Icon name="search" :size="16" />
            <TextField v-model="userQuery" clearable type="search" aria-label="搜索用户" placeholder="搜索用户，发起私信" />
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
                <textarea
                  v-model="draft"
                  rows="2"
                  maxlength="1000"
                  placeholder="写一条私信…（Enter 发送，Shift + Enter 换行）"
                  aria-label="私信内容"
                  @keydown.enter.exact="onComposeEnter"
                ></textarea>
                <div class="thread-compose-foot">
                  <span class="hint">{{ draft.length }} / 1000</span>
                  <button class="btn btn-primary btn-sm" type="submit" :disabled="sending || !draft.trim()">
                    <Icon name="send" :size="15" />
                    {{ sending ? '发送中…' : '发送' }}
                  </button>
                </div>
              </form>
            </template>
            <EmptyState v-else icon="message" title="选择一段对话" description="从左侧选择会话，或搜索用户开始新的私信。">
            </EmptyState>
          </template>

          <template v-else>
            <header v-if="notifUnread" class="thread-head thread-head--simple">
              <button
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
            <div class="notif-list">
              <p v-if="notifLoading" class="muted loading-line">正在加载通知…</p>
              <p v-else-if="!notifications.length" class="empty-inline">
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
