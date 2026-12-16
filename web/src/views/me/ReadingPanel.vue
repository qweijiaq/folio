<script setup>
import { nextTick, onMounted, ref, watch } from 'vue'
import { api } from '../../api/client'
import SelectBox from '../../components/SelectBox.vue'
import { confirmDialog } from '../../stores/confirm'
import { toast, toastError } from '../../stores/toast'
import { timeAgo, dateTimeShort } from '../../utils/format'
import { useGuardedAsync } from '../../composables/useRequest'
import EmptyState from '../../components/EmptyState.vue'
import Icon from '../../components/Icon.vue'
import Pagination from '../../components/Pagination.vue'
import { docHref } from './shared'

const emit = defineEmits(['loaded'])

const props = defineProps({ history: Boolean })
const displayedHistory = ref(props.history)
const keyword = ref('')
const kind = ref('')
const kindOptions = [
  { value: '', label: '全部类型' },
  { value: 'article', label: '文章' },
  { value: 'doc', label: '文档' }
]
const loading = ref(true)
const items = ref([])
const page = ref(1)
const total = ref(0)
const pageSize = 20
const request = useGuardedAsync()
const removing = ref(false)
const removed = ref(null)
const undoButton = ref(null)
const heading = ref(null)
const failed = ref(false)

async function load(next = page.value) {
  loading.value = true
  const { stale, value, error } = await request.run(({ signal }) =>
    api.get(props.history ? '/me/history' : '/me/favorites', { q: keyword.value.trim(), kind: kind.value, page: next, pageSize }, { signal })
  )
  if (stale) return
  displayedHistory.value = props.history
  failed.value = Boolean(error)
  if (error) toastError(error)
  else {
    if (value.total && !value.items.length && next > 1) return load(1)
    items.value = props.history
      ? value.items.map(row => ({ ...row.doc, viewedAt: row.viewedAt }))
      : value.items
    total.value = value.total
    page.value = next
  }
  loading.value = false
  emit('loaded')
}

onMounted(() => load())
watch(() => props.history, () => load(1))
watch(kind, () => load(1))
watch(keyword, (_, __, cleanup) => {
  const timer = setTimeout(() => load(1), 250)
  cleanup(() => clearTimeout(timer))
})

async function clearHistory() {
  if (!await confirmDialog({ title: '清空浏览历史', message: '清空全部浏览历史，包括筛选范围外的记录？', confirmText: '清空', danger: true })) return
  try {
    await api.del('/me/history')
    if (props.history) await load(1)
    toast('浏览历史已清空')
  } catch (err) {
    toastError(err)
  }
}

async function setFavorite(doc, restore = false) {
  if (removing.value) return
  removing.value = true
  try {
    await api.post(`/docs/${doc.id}/favorite`, { favorited: restore })
    // 恢复时收藏会重新排在首位。
    const next = restore ? 1 : (items.value.length === 1 ? Math.max(1, page.value - 1) : page.value)
    removed.value = restore ? null : doc
    if (props.history) return
    await load(next)
    if (restore) toast('已恢复收藏')
  } catch (err) {
    toastError(err)
  } finally {
    removing.value = false
    await nextTick()
    const target = undoButton.value || heading.value
    if (!props.history) target?.focus({ preventScroll: true })
  }
}
</script>

<template>
  <div class="panel" :aria-busy="loading">
    <header class="panel-head panel-head--row">
      <h2 ref="heading" tabindex="-1">{{ displayedHistory ? '浏览历史' : '我的收藏' }}</h2>
      <button v-if="displayedHistory && total" :disabled="loading" class="text-link danger" type="button" @click="clearHistory">清空历史</button>
    </header>
    <form class="admin-search reading-filter" @submit.prevent="load(1)">
      <input v-model="keyword" type="search" aria-label="搜索阅读内容" placeholder="搜索标题或摘要" />
      <SelectBox v-model="kind" :options="kindOptions" aria-label="阅读类型" />
    </form>
    <p v-if="!displayedHistory && removed" role="status" class="hint">
      已取消收藏《{{ removed.title }}》
      <button ref="undoButton" class="text-link" type="button" :disabled="removing || loading" @click="setFavorite(removed, true)">撤销</button>
    </p>
    <p v-if="loading && !items.length" class="muted loading-line">正在加载…</p>
    <button v-else-if="failed" class="btn btn-ghost btn-sm" type="button" @click="load()">重新加载</button>
    <EmptyState
      v-else-if="!items.length"
      :icon="displayedHistory ? 'clock' : 'bookmark'"
      :title="keyword || kind ? '没有匹配的内容' : displayedHistory ? '还没有浏览记录' : '还没有收藏'"
      :description="keyword || kind ? '试试其他关键词或类型。' : displayedHistory ? '读过的文章和文档会出现在这里。' : '在阅读时点一下收藏，它就会出现在这里。'"
    >
      <RouterLink to="/articles" class="btn btn-ghost btn-sm">去读点什么</RouterLink>
    </EmptyState>
    <div v-else class="content-list">
      <article v-for="doc in items" :key="doc.id" class="content-row">
        <div class="content-row-main">
          <RouterLink :to="docHref(doc)" class="content-row-title">{{ doc.title }}</RouterLink>
          <div class="content-row-meta">
            <span>{{ doc.kind === 'doc' ? '文档' : '文章' }}</span>
            <span v-if="doc.category">{{ doc.category.name }}</span>
            <span>{{ doc.author?.nickname }}</span>
            <span><time :datetime="doc.viewedAt || doc.updatedAt" :title="dateTimeShort(doc.viewedAt || doc.updatedAt)">{{ timeAgo(doc.viewedAt || doc.updatedAt) }}{{ doc.viewedAt ? '浏览' : '更新' }}</time></span>
          </div>
        </div>
        <div class="content-row-actions">
          <RouterLink v-if="displayedHistory" class="text-link" :to="docHref(doc)">重新阅读</RouterLink>
          <button v-else class="icon-btn" type="button" aria-label="取消收藏" :disabled="removing || loading" @click="setFavorite(doc)">
            <Icon name="bookmark" :size="16" />
          </button>
        </div>
      </article>
    </div>
    <Pagination v-if="!loading && !failed && total > pageSize" :page="page" :total="total" :page-size="pageSize" @change="load" />
  </div>
</template>

<style scoped>
.reading-filter { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--space-2); margin-bottom: var(--space-4); }
.reading-filter input { min-width: 0; width: 100%; }
</style>
