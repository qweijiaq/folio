<script setup>
import { pageData } from '../../router/pageData'
import { useRoute } from 'vue-router'
import SelectBox from '../../components/SelectBox.vue'
import { categories, loadCategories, invalidate as invalidateTaxonomy } from '../../stores/taxonomy'
import { computed, onMounted, ref, watch } from 'vue'
import { api } from '../../api/client'
import { auth } from '../../stores/auth'
import { toast, toastError } from '../../stores/toast'
import { confirmDialog } from '../../stores/confirm'
import { invalidateDocLinks } from '../../composables/useDocLinks'
import { timeAgo, dateTimeShort } from '../../utils/format'
import { KIND_META, SEARCHABLE_KINDS, kindDetailPath, kindLabel } from '../../utils/kinds'
import { useGuardedAsync } from '../../composables/useRequest'
import EmptyState from '../../components/EmptyState.vue'
import Icon from '../../components/Icon.vue'
import Pagination from '../../components/Pagination.vue'
import { LIST_PAGE_SIZE, reloadAfterRemove } from './shared'

const props = defineProps({ requests: { type: Array, default: () => [] } })
const grantedDocs = computed(() => new Set(props.requests.map(item => item.doc?.id)))
const emit = defineEmits(['loaded'])

const { run: guardedRun } = useGuardedAsync()

const loading = ref(true)
const exporting = ref(false)
const docs = ref([])
const statusFilter = ref('')
const route = useRoute()
const kindFilter = ref(SEARCHABLE_KINDS.includes(route.query.kind) ? route.query.kind : '')
const mine = ref(route.query.mine === '1')
const keyword = ref('')
const category = ref('')
const categoryOptions = computed(() => [
  { value: '', label: '全部分类' },
  ...categories.value.map(item => ({ value: String(item.id), label: item.name }))
])
const docPage = ref(1)
const docTotal = ref(0)

const isSuper = computed(() => auth.user?.role === 'super_admin')

// loadDocs 加载后台文档列表。
async function loadDocs(page = docPage.value, initial = false) {
  docPage.value = page
  const { stale, value, error } = await guardedRun(({ signal }) =>
    initial ? pageData(route, signal) : api.get(
      '/admin/docs',
      {
        page,
        pageSize: LIST_PAGE_SIZE,
        status: statusFilter.value || undefined,
        mine: mine.value ? '1' : undefined,
        q: keyword.value.trim() || undefined,
        categoryID: category.value || undefined,
        kind: kindFilter.value || undefined
      },
      { signal }
    )
  )
  if (stale) return
  if (error) {
    toastError(error)
  } else {
    docs.value = value.items
    docTotal.value = value.total
  }
  loading.value = false
  emit('loaded')
}

// applyDocFilter 应用文档筛选并重置分页。
async function applyDocFilter() {
  docPage.value = 1
  await loadDocs(1)
}

// exportContent 导出全部内容归档。
async function exportContent() {
  exporting.value = true
  try {
    const response = await fetch('/api/admin/export', {
      headers: { Accept: 'application/zip' },
      credentials: 'same-origin'
    })
    if (!response.ok) {
      let message = '导出失败'
      try {
        const data = await response.json()
        message = data.error || message
      } catch {
        /* ignore */
      }
      toast(message, 'error')
      return
    }
    const blob = await response.blob()
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    // 优先用服务端 Content-Disposition 里的文件名（含导出时间），拿不到再退回日期。
    const disposition = response.headers.get('content-disposition') || ''
    const matched = /filename="([^"]+)"/.exec(disposition)
    link.download = matched ? matched[1] : `folio-export-${new Date().toISOString().slice(0, 10)}.zip`
    document.body.appendChild(link)
    link.click()
    link.remove()
    // 延迟释放：大归档在部分浏览器里下载还没开始就 revoke 会直接失败。
    setTimeout(() => URL.revokeObjectURL(url), 4000)
    toast('全站归档已开始下载')
  } catch {
    toast('导出失败，请检查网络', 'error')
  } finally {
    exporting.value = false
  }
}

// removeDoc 删除指定文档。
async function removeDoc(doc) {
  if (!(await confirmDialog({ title: '删除内容', message: `删除「${doc.title}」？文档的子文档和所有互动也会一并删除。`, confirmText: '删除', danger: true }))) return
  try {
    await api.del(`/docs/${doc.id}`)
    await reloadAfterRemove(docs, docPage, loadDocs)
    // 删除文档会动到分类/标签计数与交叉链接：共享缓存一并失效。
    invalidateTaxonomy()
    invalidateDocLinks()
    toast('已删除')
  } catch (err) {
    toastError(err)
  }
}

// docHref 生成后台文档的查看或编辑地址。
function docHref(doc) {
  return kindDetailPath(doc.kind, doc.id)
}

watch(() => [route.query.kind, route.query.mine], ([kind, own], [prevKind, prevOwn]) => {
  if (route.name !== 'admin' || (route.query.tab || 'content') !== 'content') return
  if (kind === prevKind && own === prevOwn) return
  kindFilter.value = SEARCHABLE_KINDS.includes(kind) ? kind : ''
  mine.value = own === '1'
  loadDocs(1)
})

onMounted(() => {
  loadCategories().catch(toastError)
  loadDocs(1, true)
})
</script>

<template>
  <div class="panel">
    <header class="panel-head panel-head--row">
      <div>
        <h2>内容管理</h2>
        <p v-if="mine || !isSuper">这里只显示你创建的内容。</p>
      </div>
      <div class="admin-actions">
        <button
          class="btn btn-ghost btn-sm"
          type="button"
          :disabled="exporting"
          aria-label="导出全站归档（zip）"
          title="导出全站归档（zip）：正文、项目和历史归档，上传文件需另行备份"
          @click="exportContent"
        >
          {{ exporting ? '导出中…' : '导出归档' }}
        </button>
        <RouterLink to="/write" class="btn btn-ghost btn-sm">写文章</RouterLink>
        <RouterLink to="/write?kind=doc" class="btn btn-primary btn-sm">新建文档</RouterLink>
      </div>
    </header>

    <form class="admin-search content-search" @submit.prevent="applyDocFilter">
      <input v-model="keyword" type="search" aria-label="搜索标题" placeholder="搜索标题" />
      <SelectBox v-if="isSuper" v-model="mine" aria-label="内容范围"
        :options="[{ value: false, label: '全站内容' }, { value: true, label: '我的内容' }]" @update:model-value="applyDocFilter" />
      <SelectBox v-if="!kindFilter || kindFilter === 'article'" v-model="category" :options="categoryOptions" aria-label="内容分类" @update:model-value="applyDocFilter" />
      <button type="submit" class="btn btn-ghost">搜索</button>
    </form>
    <div class="admin-filters">
      <div class="tag-row">
        <button class="tag" :aria-pressed="statusFilter === ''" :class="{ 'tag--active': statusFilter === '' }" type="button" @click="statusFilter = ''; applyDocFilter()">全部状态</button>
        <button class="tag" :aria-pressed="statusFilter === 'published'" :class="{ 'tag--active': statusFilter === 'published' }" type="button" @click="statusFilter = 'published'; applyDocFilter()">已发布</button>
        <button class="tag" :aria-pressed="statusFilter === 'scheduled'" :class="{ 'tag--active': statusFilter === 'scheduled' }" type="button" @click="statusFilter = 'scheduled'; applyDocFilter()">定时发布</button>
        <button class="tag" :aria-pressed="statusFilter === 'draft'" :class="{ 'tag--active': statusFilter === 'draft' }" type="button" @click="statusFilter = 'draft'; applyDocFilter()">草稿</button>
      </div>
      <div class="tag-row">
        <button class="tag" :aria-pressed="kindFilter === ''" :class="{ 'tag--active': kindFilter === '' }" type="button" @click="kindFilter = ''; applyDocFilter()">全部类型</button>
        <button
          v-for="kind in SEARCHABLE_KINDS"
          :key="kind"
          class="tag"
          :aria-pressed="kindFilter === kind" :class="{ 'tag--active': kindFilter === kind }"
          type="button"
          @click="kindFilter = kind; category = ''; applyDocFilter()"
        >
          {{ KIND_META[kind].label }}
        </button>
      </div>
    </div>

    <p v-if="loading" class="muted loading-line">正在加载…</p>
    <EmptyState v-else-if="!docs.length" icon="edit" title="还没有内容" description="写一篇文章，或创建一篇文档。">
      <RouterLink to="/write" class="btn btn-primary btn-sm">开始写作</RouterLink>
    </EmptyState>
    <div v-else class="content-list">
      <article v-for="doc in docs" :key="doc.id" class="content-row">
        <div class="content-row-main">
          <RouterLink :to="docHref(doc)" class="content-row-title">{{ doc.title }}</RouterLink>
          <div class="content-row-meta">
            <span class="badge" :class="doc.status === 'draft' ? 'badge-draft' : doc.status === 'scheduled' ? 'badge-scheduled' : 'badge-live'">
              {{ doc.status === 'draft' ? '草稿' : doc.status === 'scheduled' ? '定时发布' : '已发布' }}
            </span>
            <span>{{ kindLabel(doc.kind) }}</span>
            <span v-if="doc.category">{{ doc.category.name }}</span>
            <span v-if="isSuper" class="admin-author">
              @{{ doc.author?.username }} · {{ doc.author?.nickname }}
            </span>
            <time :datetime="doc.updatedAt" :title="dateTimeShort(doc.updatedAt)">{{ timeAgo(doc.updatedAt) }}更新</time>
            <span>{{ doc.viewCount }} 阅读</span>
            <span v-if="doc.commentCount">{{ doc.commentCount }} 评论</span>
          </div>
        </div>
        <div class="content-row-actions">
          <RouterLink v-if="doc.kind === 'doc' && grantedDocs.has(doc.id)" :to="{ name: 'admin', query: { tab: 'requests', doc: doc.id } }" class="text-link">阅读授权</RouterLink>
          <RouterLink :to="`/write/${doc.id}`" class="btn btn-ghost btn-sm">编辑</RouterLink>
          <button class="icon-btn danger" type="button" aria-label="删除" @click="removeDoc(doc)">
            <Icon name="trash" :size="17" />
          </button>
        </div>
      </article>
    </div>
    <Pagination v-if="!loading" :page="docPage" :total="docTotal" :page-size="LIST_PAGE_SIZE" @change="loadDocs" />
  </div>
</template>

<style scoped>
.content-search { display: flex; align-items: center; flex-wrap: wrap; gap: var(--space-2); }
.content-search input { flex: 1 1 14em; min-width: 0; }
.content-search .select-box { width: auto; max-width: 100%; }
</style>
