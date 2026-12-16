import { ref } from 'vue'
import { api } from '../api/client'
import { refreshInbox } from '../stores/auth'
import { toast, toastError } from '../stores/toast'
import { useGuardedAsync } from './useRequest'
import {
  createFailureGate,
  isManualLoad,
  isModerationNotification,
  notificationIcon,
  notificationTarget,
  notificationText
} from '../utils/messages'

// 通知中心：筛选/未读计数/标记已读，与私信线程互不耦合。
export function useNotificationsFeed() {
  const notifications = ref([])
  const notifUnread = ref(0)
  const notifCounts = ref({})
  const notifFilter = ref('all')
  const notifUnreadOnly = ref(false)
  const notifLoading = ref(false)
  const notifFilters = [
    { key: 'all', label: '全部' },
    { key: 'comment', label: '评论' },
    { key: 'like', label: '点赞' },
    { key: 'access_request', label: '阅读申请' },
    { key: 'access_result', label: '申请结果' }
  ]

  const notifGuard = useGuardedAsync()
  const notifPollGate = createFailureGate()

  // loadNotifications 按筛选条件加载通知列表。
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
      // 轮询失败静默保数据（notifications 不动），连续故障只弹首次；手动操作照常提示。
      if (isManualLoad(auto)) {
        toastError(err)
      } else if (notifPollGate.onFailure()) {
        toastError(err)
      }
      return
    }
    notifPollGate.onSuccess()
    notifications.value = data.items || []
    notifCounts.value = data.counts || {}
    notifUnread.value = (data.unread || 0)
  }

  // setNotifFilter 切换通知筛选条件。
  function setNotifFilter(key) {
    if (notifFilter.value === key) return
    notifFilter.value = key
    loadNotifications()
  }

  // markNotificationRead 将单条通知标记为已读。
  async function markNotificationRead(item) {
    if (item.read) return
    item.read = true
    notifUnread.value = Math.max(0, notifUnread.value - 1)
    try {
      const data = await api.post(`/notifications/${item.id}/read`)
      if (typeof data.unread === 'number') {
        notifUnread.value = data.unread
      }
      await refreshInbox()
    } catch {
      item.read = false
      notifUnread.value += 1
    }
  }

  // markAllNotificationsRead 将全部通知标记为已读。
  async function markAllNotificationsRead() {
    try {
      await api.post('/notifications/read')
      notifications.value = notifications.value.map((item) => ({ ...item, read: true }))
      notifUnread.value = 0
      await refreshInbox()
      toast('通知已全部标为已读')
    } catch (err) {
      toastError(err)
    }
  }

  // notifLink 生成通知的跳转地址。
  function notifLink(item) {
    // 无目标（作者侧审核通知）时回退到当前通知页，避免生成 /u/undefined 这类死链。
    return notificationTarget(item) || '/messages?tab=notifications'
  }

  // notifText 生成通知展示文案。
  function notifText(item) {
    return notificationText(item)
  }

  // notifIcon 返回通知类型对应的图标。
  function notifIcon(item) {
    return notificationIcon(item)
  }

  // 审核通知是纯文本结果，不展示 actor 头像与「评论了…」模板。
  function isResultNotice(item) {
    return isModerationNotification(item)
  }

  return {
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
  }
}
