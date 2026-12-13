<script setup>
// 我的阅读申请面板：自加载 + loaded 事件；撤回后重拉本列表（原实现调 loadTab）。
import { onMounted, ref } from 'vue'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import { confirmDialog } from '../../stores/confirm'
import { timeAgo, dateTimeShort } from '../../utils/format'
import EmptyState from '../../components/EmptyState.vue'

const emit = defineEmits(['loaded'])

const loading = ref(true)
const outgoingRequests = ref([])
const cancellingRequest = ref(0)

function accessStatusLabel(status) {
  return { pending: '待处理', approved: '已通过', denied: '已拒绝', cancelled: '已撤回' }[status] || status
}

async function loadRequests() {
  loading.value = true
  try {
    const data = await api.get('/me/access-requests/outgoing')
    outgoingRequests.value = data.items || []
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
    emit('loaded')
  }
}

async function cancelOutgoingRequest(item) {
  if (!(await confirmDialog({ title: '撤回阅读申请', message: '撤回这条阅读申请？', confirmText: '撤回' }))) return
  cancellingRequest.value = item.id
  try {
    await api.del(`/access-requests/${item.id}`)
    await loadRequests()
    toast('已撤回阅读申请')
  } catch (err) {
    toastError(err)
  } finally {
    cancellingRequest.value = 0
  }
}

onMounted(loadRequests)
</script>

<template>
  <div class="panel">
    <header class="panel-head">
      <h2>我的阅读申请</h2>
      <p>你向私密文档作者提交的阅读申请会显示在这里。待处理申请可以撤回。</p>
    </header>

    <p v-if="loading" class="muted loading-line">正在加载…</p>
    <EmptyState
      v-else-if="!outgoingRequests.length"
      icon="lock"
      title="还没有阅读申请"
      description="打开一篇私密文档链接并提交申请后，进度会显示在这里。"
    />
    <div v-else class="content-list">
      <article v-for="item in outgoingRequests" :key="item.id" class="content-row access-outgoing-row">
        <div class="content-row-main">
          <div class="content-row-title">私密文档 #{{ item.docID }}</div>
          <div class="content-row-meta">
            <span v-if="item.owner?.nickname">作者 {{ item.owner.nickname }}</span>
            <span><time :datetime="item.createdAt" :title="dateTimeShort(item.createdAt)">{{ timeAgo(item.createdAt) }}</time></span>
            <span v-if="item.handledAt">处理于 <time :datetime="item.handledAt" :title="dateTimeShort(item.handledAt)">{{ timeAgo(item.handledAt) }}</time></span>
          </div>
          <p v-if="item.note" class="access-request-note">{{ item.note }}</p>
        </div>
        <div class="content-row-actions">
          <span class="badge" :class="item.status === 'approved' ? 'badge-live' : item.status === 'denied' ? 'access-badge-denied' : ''">
            {{ accessStatusLabel(item.status) }}
          </span>
          <RouterLink v-if="item.status === 'approved'" :to="`/docs/${item.docID}`" class="btn btn-ghost btn-sm">去阅读</RouterLink>
          <RouterLink v-else-if="item.status === 'denied' || item.status === 'cancelled'" :to="`/docs/${item.docID}`" class="text-link">重新申请</RouterLink>
          <button v-else class="text-link danger" type="button" :disabled="cancellingRequest === item.id" @click="cancelOutgoingRequest(item)">
            {{ cancellingRequest === item.id ? '撤回中…' : '撤回' }}
          </button>
        </div>
      </article>
    </div>
  </div>
</template>
