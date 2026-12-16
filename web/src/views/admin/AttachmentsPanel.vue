<script setup>
import { onMounted, ref } from 'vue'
import { api } from '../../api/client'
import { useGuardedAsync } from '../../composables/useRequest'
import { formatBytes, truncateMiddle } from '../../utils/format'
import { kindLabel } from '../../utils/kinds'
import Pagination from '../../components/Pagination.vue'
import { LIST_PAGE_SIZE } from './shared'

const emit = defineEmits(['loaded'])
const { run } = useGuardedAsync()
const query = ref('')
const rows = ref([])
const total = ref(0)
const page = ref(1)
const loading = ref(true)
const failure = ref('')
async function load(next) {
  loading.value = true
  const { value, error, stale } = await run(({ signal }) =>
    api.get('/admin/attachments', { q: query.value.trim(), page: next, pageSize: LIST_PAGE_SIZE }, { signal }))
  if (stale) return
  failure.value = error ? '附件读取失败，请重试。' : ''
  if (!error) {
    rows.value = value.items
    total.value = value.total
    page.value = next
  }
  loading.value = false
  emit('loaded')
}
onMounted(() => load(1))
</script>

<template>
  <div class="panel" :aria-busy="loading">
    <header class="panel-head">
      <h2>附件</h2>
      <p>在原文中增删或调整顺序，移除附件只会解除它与这篇内容的关联。</p>
    </header>
    <form class="admin-search" @submit.prevent="load(1)">
      <input v-model="query" type="search" placeholder="搜索所属文章或文档" aria-label="所属内容标题" />
      <button class="btn btn-ghost btn-sm" type="submit" :disabled="loading">搜索</button>
    </form>
    <p v-if="failure" role="alert">{{ failure }}</p>
    <p v-else-if="loading && !rows.length" class="loading-line">正在读取附件…</p>
    <p v-else-if="!rows.length" class="hint">没有找到带附件的内容。</p>
    <div v-else class="content-list">
      <article v-for="doc in rows" :key="doc.id" class="content-row">
        <div class="content-row-main">
          <RouterLink class="content-row-title" :to="'/write/' + doc.id">{{ doc.title }}</RouterLink>
          <p class="hint">{{ kindLabel(doc.kind) }} · {{ doc.files.length }} 个附件</p>
          <div v-for="(file, index) in doc.files" :key="index" class="file-line">
            <span :title="file.title">{{ truncateMiddle(file.title, 38) }}</span>
            <span>{{ file.kind === 'link' ? '外部链接' : formatBytes(file.size) }}</span>
          </div>
        </div>
        <RouterLink class="text-link" :to="{ path: '/write/' + doc.id, query: { attachments: '1' } }">管理附件</RouterLink>
      </article>
    </div>
    <Pagination v-if="!failure && total > LIST_PAGE_SIZE" :page="page" :page-size="LIST_PAGE_SIZE" :total="total" @change="load" />
  </div>
</template>

<style scoped>
.file-line { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: baseline; gap: var(--space-3); margin-top: var(--space-2); overflow-wrap: anywhere; }
.file-line span:last-child { font-variant-numeric: tabular-nums; color: var(--ink-soft); font-size: var(--fs-meta); }
.content-row > .text-link { flex: none; }
</style>
