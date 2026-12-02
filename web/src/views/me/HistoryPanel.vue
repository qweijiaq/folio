<script setup>
// 浏览历史面板：自加载 + loaded 事件（壳层据此摘首屏遮罩）。
import { onMounted, ref } from 'vue'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import { confirmDialog } from '../../stores/confirm'
import { timeAgo } from '../../utils/format'
import EmptyState from '../../components/EmptyState.vue'
import { docHref } from './shared'

const emit = defineEmits(['loaded'])

const loading = ref(true)
const history = ref([])

async function loadHistory() {
  try {
    const data = await api.get('/me/history', { pageSize: 50 })
    history.value = data.items
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
    emit('loaded')
  }
}

async function clearHistory() {
  if (!(await confirmDialog({ title: '清空浏览历史', message: '清空全部浏览历史？', confirmText: '清空', danger: true }))) return
  try {
    await api.del('/me/history')
    history.value = []
    toast('浏览历史已清空')
  } catch (err) {
    toastError(err)
  }
}

onMounted(loadHistory)
</script>

<template>
  <div class="panel">
    <header class="panel-head panel-head--row">
      <div>
        <h2>浏览历史</h2>
        <p>最近打开过的文章与文档，按时间倒序排列。</p>
      </div>
      <button v-if="history.length" class="btn btn-ghost btn-sm" type="button" @click="clearHistory">
        清空历史
      </button>
    </header>

    <p v-if="loading" class="muted loading-line">正在加载…</p>
    <EmptyState
      v-else-if="!history.length"
      icon="clock"
      title="还没有浏览记录"
      description="打开一篇文章或文档后，它会出现在这里。"
    >
      <RouterLink to="/articles" class="btn btn-ghost btn-sm">去读点什么</RouterLink>
    </EmptyState>
    <div v-else class="content-list">
      <article v-for="item in history" :key="item.doc.id" class="content-row">
        <div class="content-row-main">
          <RouterLink :to="docHref(item.doc)" class="content-row-title">{{ item.doc.title }}</RouterLink>
          <div class="content-row-meta">
            <span>{{ item.doc.kind === 'doc' ? '文档' : '文章' }}</span>
            <span v-if="item.doc.category">{{ item.doc.category.name }}</span>
            <span>{{ item.doc.author?.nickname }}</span>
            <span>{{ timeAgo(item.viewedAt) }}浏览</span>
          </div>
        </div>
        <div class="content-row-actions">
          <RouterLink :to="docHref(item.doc)" class="btn btn-ghost btn-sm">重新阅读</RouterLink>
        </div>
      </article>
    </div>
  </div>
</template>
