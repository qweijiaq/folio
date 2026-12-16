<script setup>
import { useRoute } from 'vue-router'
import { computed, onMounted, ref } from 'vue'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import { confirmDialog } from '../../stores/confirm'
import { timeAgo, dateTimeShort } from '../../utils/format'
import { useGuardedAsync } from '../../composables/useRequest'
import UserAvatar from '../../components/UserAvatar.vue'
import EmptyState from '../../components/EmptyState.vue'

const emit = defineEmits(['loaded', 'sync'])

const { run: guardedRun } = useGuardedAsync()

const loading = ref(true)
const accessRequests = ref([])
const route = useRoute()
const visibleRequests = computed(() => route.query.doc
  ? accessRequests.value.filter(item => String(item.doc?.id) === route.query.doc)
  : accessRequests.value)
const handlingRequest = ref(0)

// loadAccessRequests 加载待处理的访问申请。
async function loadAccessRequests() {
  const { stale, value, error } = await guardedRun(({ signal }) => api.get('/me/access-requests', undefined, { signal }))
  if (stale) return
  if (error) toastError(error)
  else accessRequests.value = value.items || []
  // 侧栏「阅读申请」角标与面板共用同一份列表：同步给壳层。
  emit('sync', accessRequests.value)
  loading.value = false
  emit('loaded')
}

// accessRequestStatusLabel 返回访问申请状态的展示文案。
function accessRequestStatusLabel(status) {
  return { pending: '待处理', approved: '已通过', denied: '已拒绝', cancelled: '已撤回' }[status] || status
}

// handleAccessRequest 批准或拒绝访问申请。
async function handleAccessRequest(item, action) {
  let verb = action === 'approve' ? '通过' : '拒绝'
  if (action === 'deny' && item.status === 'approved') verb = '撤销访问'
  if (!(await confirmDialog({ title: `${verb}阅读权限`, message: `${verb}「${item.requester?.nickname || '读者'}」阅读《${item.doc?.title || '私密文档'}》的权限？`, confirmText: verb, danger: action === 'deny' }))) return
  handlingRequest.value = item.id
  try {
    await api.put(`/access-requests/${item.id}`, { action })
    await loadAccessRequests()
    toast(action === 'approve' ? '已通过阅读申请' : verb === '撤销访问' ? '已撤销阅读权限' : '已拒绝阅读申请')
  } catch (err) {
    toastError(err)
  } finally {
    handlingRequest.value = 0
  }
}

onMounted(loadAccessRequests)
</script>

<template>
  <div class="panel">
    <header class="panel-head">
      <h2>阅读申请</h2>
      <RouterLink v-if="route.query.doc" class="text-link" to="/admin?tab=requests">查看全部授权记录</RouterLink>
      <p>已停止接收新申请。你仍可处理此前提交的申请，或撤销已有访问权限。</p>
    </header>

    <p v-if="loading" class="muted loading-line">正在加载阅读申请…</p>
    <EmptyState
      v-else-if="!visibleRequests.length"
      icon="lock"
      title="还没有阅读申请"
      description="没有历史阅读申请。"
    />
    <div v-else class="access-request-list">
      <article v-for="item in visibleRequests" :key="item.id" class="access-request-row" :class="`is-${item.status}`">
        <UserAvatar :username="item.requester?.username" :nickname="item.requester?.nickname" :size="38" />
        <div class="access-request-main">
          <p class="access-request-line">
            <strong>{{ item.requester?.nickname }}</strong>
            <span>@{{ item.requester?.username }}</span>
            申请阅读
            <RouterLink :to="`/docs/${item.doc?.id}`" class="text-link">《{{ item.doc?.title || '私密文档' }}》</RouterLink>
          </p>
          <p v-if="item.note" class="access-request-note">{{ item.note }}</p>
          <span class="access-request-time"><time :datetime="item.createdAt" :title="dateTimeShort(item.createdAt)">{{ timeAgo(item.createdAt) }}</time><template v-if="item.handledAt"> · 处理于 <time :datetime="item.handledAt" :title="dateTimeShort(item.handledAt)">{{ timeAgo(item.handledAt) }}</time></template></span>
        </div>
        <span class="badge" :class="item.status === 'approved' ? 'badge-live' : item.status === 'denied' ? 'access-badge-denied' : ''">
          {{ accessRequestStatusLabel(item.status) }}
        </span>
        <div v-if="item.status === 'pending' || item.status === 'approved'" class="access-request-actions">
          <button v-if="item.status === 'pending'" class="btn btn-primary btn-sm" type="button" :disabled="handlingRequest === item.id" @click="handleAccessRequest(item, 'approve')">通过</button>
          <button v-if="item.status === 'pending'" class="btn btn-ghost btn-sm" type="button" :disabled="handlingRequest === item.id" @click="handleAccessRequest(item, 'deny')">拒绝</button>
          <button v-if="item.status === 'approved'" class="btn btn-ghost btn-sm access-revoke-btn" type="button" :disabled="handlingRequest === item.id" @click="handleAccessRequest(item, 'deny')">撤销访问</button>
        </div>
      </article>
    </div>
  </div>
</template>
