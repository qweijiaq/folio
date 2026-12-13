<script setup>
import SectionHeading from '../components/SectionHeading.vue'
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import { auth } from '../stores/auth'
import { toastError } from '../stores/toast'
import { tags as allTags, loadTags } from '../stores/taxonomy'
import DocCard from '../components/DocCard.vue'
import DocCardSkeleton from '../components/DocCardSkeleton.vue'
import EmptyState from '../components/EmptyState.vue'
import Icon from '../components/Icon.vue'
import Pagination from '../components/Pagination.vue'
import NavigatePanel from '../components/NavigatePanel.vue'
import { usePageMeta } from '../composables/usePageMeta'
import { useGuardedAsync } from '../composables/useRequest'
import { WRITABLE_KINDS, kindLabel } from '../utils/kinds'
import '../styles/pages/docs.css'
import '../styles/pages/site-misc.css'

const route = useRoute()
const router = useRouter()
const { run: guardedRun, abort } = useGuardedAsync()
const groupRequest = useGuardedAsync()

// 搜索历史按用户命名空间存（登出清理依赖该前缀）；旧全局 key 不再读写。
function historyKey() {
  return `folio.search.history.${auth.user?.id || 'anon'}`
}

const query = ref(String(route.query.q || ''))
const tab = ref('all')
// 页码以 URL 为唯一事实源，翻页写 route.query.page 后由 watch 统一触发。
const page = computed(() => Number(route.query.page) || 1)
const pageSize = 12
const items = ref([])
const total = ref(0)
const counts = reactive({ all: 0, article: 0, doc: 0, faq: 0, reading: 0, report: 0 })
// 搜索页签：覆盖全部内容型 kind；计数为 0 的页签不渲染，避免一排空页签。
const SEARCH_TABS = WRITABLE_KINDS.map((kind) => ({ key: kind, label: kindLabel(kind) }))
const visibleTabs = computed(() => SEARCH_TABS.filter((item) => (counts[item.key] || 0) > 0))
const relatedTags = ref([])
// 全站分组结果：文章/资源/项目/合集/策展/外链作品各成一组，一眼看清命中哪些类型。
const groups = ref([])
// 热门标签走 taxonomy store 的全量桶，仅在本页截前 14 个。
const popularTags = computed(() => allTags.value.slice(0, 14))
const history = ref(readHistory())
const loading = ref(false)
const searched = ref(false)
// 视图切换：普通搜索 / 问 AI 找。默认普通搜索。
const mode = ref('search')

const keyword = computed(() => String(route.query.q || '').trim())
const activeTag = computed(() => String(route.query.tag || '').trim())
const label = computed(() => activeTag.value || keyword.value)

usePageMeta(() => ({
  title: label.value ? `搜索：${label.value}` : '搜索',
  description: '在知微的文章、文档、问答、书单与报告中搜索。',
  noindex: true,
  url: '/search'
}))

function readHistory() {
  try {
    const value = JSON.parse(localStorage.getItem(historyKey()) || '[]')
    return Array.isArray(value) ? value.slice(0, 8) : []
  } catch {
    return []
  }
}

function rememberSearch(value) {
  const text = value.trim()
  if (!text) return
  history.value = [text, ...history.value.filter((item) => item !== text)].slice(0, 8)
  try {
    localStorage.setItem(historyKey(), JSON.stringify(history.value))
  } catch {
    /* ignore */
  }
}

// 分组只跟关键词相关。切换类型和翻页时不拆掉已有分组，也不重复请求。
watch(keyword, async (q) => {
  groupRequest.abort()
  groups.value = []
  if (!q) return
  const { stale, value, error } = await groupRequest.run(({ signal }) => api.get('/search/all', { q }, { signal }))
  if (stale) return
  if (error) return toastError(error)
  groups.value = value.groups || []
}, { immediate: true })

async function run() {
  if (!label.value) {
    abort()
    loading.value = false
    items.value = []
    total.value = 0
    searched.value = false
    return
  }
  loading.value = true
  searched.value = true
  const { stale, value, error } = await guardedRun(({ signal }) =>
    api.get(
      '/search',
      {
        q: keyword.value || undefined,
        tag: activeTag.value || undefined,
        kind: tab.value === 'all' ? undefined : tab.value,
        page: page.value,
        pageSize
      },
      { signal }
    )
  )
  if (stale) return
  loading.value = false
  if (error) return toastError(error)
  items.value = value.items || []
  total.value = value.total || 0
  Object.assign(counts, { all: 0, article: 0, doc: 0, faq: 0, reading: 0, report: 0 }, value.counts || {})
  // 过滤 rating:5 / type:book 这类内部系统标签：它们不是读者会搜的词，泄漏出来满是机器味。
  relatedTags.value = (value.tags || []).filter((tag) => !tag.name?.includes(':'))
  if (keyword.value) {
    rememberSearch(keyword.value)
  }
}

// URL 里只保留 page>1；返回 false 表示目标与当前 query 相同（watch 不会触发，需自行 run）。
function applyQuery(next, { replace = false } = {}) {
  const query = { ...next }
  if (query.page === undefined || query.page === null || Number(query.page) <= 1) delete query.page
  const same = JSON.stringify(query) === JSON.stringify(route.query)
  if (!same) (replace ? router.replace : router.push)({ name: 'search', query })
  return same
}

function submit() {
  const value = query.value.trim()
  if (!value) return
  if (keyword.value === value && !activeTag.value) {
    if (applyQuery(route.query, { replace: true })) run()
  } else {
    applyQuery({ q: value })
  }
}

function setTab(value) {
  if (tab.value === value) return
  tab.value = value
  // 切 tab 回第一页：URL 里有 page 就交给 watch，否则直接跑一次。
  if (applyQuery({ ...route.query, page: undefined }, { replace: true })) run()
}

function changePage(value) {
  applyQuery({ ...route.query, page: value }, { replace: true })
  document.querySelector('.search-results')?.scrollIntoView({ behavior: 'smooth', block: 'start' })
}

function searchFor(value) {
  router.push({ name: 'search', query: { q: value } })
}

function searchTag(name) {
  router.push({ name: 'search', query: { tag: name } })
}

function clearSearch() {
  query.value = ''
  router.push({ name: 'search' })
}

function clearHistory() {
  history.value = []
  try {
    localStorage.removeItem(historyKey())
  } catch {
    /* ignore */
  }
}

watch(
  () => [String(route.query.q || ''), String(route.query.tag || ''), String(route.query.page || '')],
  ([q, tag], prev) => {
    query.value = keyword.value
    // q/tag 变化视为新检索：回到全部 tab（page 变化只翻页，不重置 tab）。
    if (!prev || prev[0] !== q || prev[1] !== tag) {
      tab.value = 'all'
      items.value = []
      relatedTags.value = []
      total.value = 0
      for (const key of Object.keys(counts)) counts[key] = 0
    }
    run()
  },
  { immediate: true }
)

// 空搜索页的「最近更新」：第一次来的人不知道搜什么，直接给可点的内容比只给标签有用。
const recentDocs = ref([])
async function loadRecent() {
  try {
    const data = await api.get('/site')
    recentDocs.value = (data.recent || []).slice(0, 4)
  } catch {
    recentDocs.value = []
  }
}

// 「查看更多」跳到对应资源的完整列表页。work 区分轨迹/观止：看首条外链属于哪边，
// 更稳的做法是看命中类型——这里用首条 URL 是否含 /watch 判断（与频道命名一致）。
const MORE_PATHS = {
  document: '/articles',
  media: '/media',
  project: '/projects',
  series: '/series',
  collection: '/collections'
}
function morePath(key, group) {
  if (key === 'work') {
    const first = group?.items?.[0]
    return first?.url?.includes('/watch') ? '/watch' : '/trajectory'
  }
  return MORE_PATHS[key] || ''
}

onMounted(() => {
  loadTags()
  loadRecent()
})
</script>

<template>
  <div class="page search-page">
    <SectionHeading title="搜索" seal="寻章" />
    <div class="search-hero container">
      <form class="search-form" @submit.prevent="submit">
        <Icon name="search" :size="20" />
        <input v-model="query" type="search" placeholder="输入标题、摘要、正文或标签…" aria-label="搜索" />
        <button class="btn btn-primary" type="submit">搜索</button>
      </form>
      <div class="search-mode-toggle">
        <button type="button" :class="{ 'is-active': mode === 'search' }" @click="mode = 'search'">普通搜索</button>
        <button type="button" :class="{ 'is-active': mode === 'ai' }" @click="mode = 'ai'">问 AI 找</button>
      </div>
      <p v-if="searched && mode === 'search'" class="search-summary">
        <template v-if="activeTag">标签「{{ activeTag }}」相关的内容共 <strong>{{ counts.all }}</strong> 条</template>
        <template v-else>与「{{ keyword }}」相关的内容共 <strong>{{ counts.all }}</strong> 条</template>
        <span class="search-sort-hint">{{ keyword ? '按相关度排序' : '按更新时间排序' }}</span>
      </p>
    </div>

    <div class="container">
      <NavigatePanel v-if="mode === 'ai'" />
      <template v-if="mode === 'search'">
      <div v-if="searched" class="tabs">
        <button type="button" :class="{ active: tab === 'all' }" @click="setTab('all')">全部 <span>{{ counts.all }}</span></button>
        <button
          v-for="item in visibleTabs"
          :key="item.key"
          type="button"
          :class="{ active: tab === item.key }"
          @click="setTab(item.key)"
        >
          {{ item.label }} <span>{{ counts[item.key] }}</span>
        </button>
      </div>

      <div v-if="searched && relatedTags.length" class="search-related-tags">
        <span>相关标签</span>
        <button v-for="tag in relatedTags" :key="tag.name" type="button" class="tag" @click="searchTag(tag.name)">
          {{ tag.name }} <span class="tag-count">{{ tag.count }}</span>
        </button>
      </div>

      <!-- 全站分组结果：命中哪些资源类型一目了然，每类前几条 + 查看全部。 -->
      <section v-if="searched && groups.length" class="search-groups">
        <div v-for="group in groups" :key="group.key" class="search-group">
          <header class="search-group-head">
            <h2>{{ group.label }}</h2>
            <span class="search-group-count">{{ group.total }} 条</span>
          </header>
          <div class="search-group-list">
            <component
              :is="item.external ? 'a' : 'RouterLink'"
              v-for="item in group.items"
              :key="`${group.key}-${item.id}`"
              class="search-group-row"
              :to="item.external ? undefined : item.url"
              :href="item.external ? item.url : undefined"
              :target="item.external ? '_blank' : undefined"
              :rel="item.external ? 'noopener noreferrer' : undefined"
            >
              <span class="search-group-badge">{{ item.badge }}</span>
              <span class="search-group-main">
                <strong>{{ item.title }}</strong>
                <span v-if="item.summary">{{ item.summary }}</span>
              </span>
            </component>
          </div>
          <RouterLink
            v-if="group.total > group.items.length && morePath(group.key)"
            :to="morePath(group.key, group)"
            class="text-link search-group-more"
          >
            查看更多 {{ group.total }} 条
          </RouterLink>
        </div>
      </section>

      <section class="search-results" :aria-busy="loading">
        <div v-if="loading && !items.length && !groups.length" class="doc-grid">
          <DocCardSkeleton v-for="i in 4" :key="i" />
        </div>
        <EmptyState
          v-else-if="searched && !loading && !total && !groups.length"
          icon="search"
          title="没有找到相关内容"
          :description="activeTag ? '这个标签下暂时没有内容。' : '试试更短的关键词，或者从下面的标签开始。'"
        >
          <button class="btn btn-ghost btn-sm" type="button" @click="clearSearch">重新搜索</button>
        </EmptyState>
        <div v-else-if="searched && (!groups.length || tab !== 'all')" class="doc-grid">
          <DocCard v-for="doc in items" :key="`${doc.kind}-${doc.id}`" :doc="doc" :highlight="keyword" />
        </div>
        <Pagination v-if="searched && total > pageSize" :page="page" :total="total" :page-size="pageSize" @change="changePage" />
      </section>

      <section v-if="!searched" class="search-discovery">
        <div v-if="history.length" class="search-discovery-block">
          <header>
            <span class="eyebrow">最近</span>
            <button class="text-link" type="button" @click="clearHistory">清空</button>
          </header>
          <div class="search-chip-row">
            <button v-for="item in history" :key="item" type="button" class="tag" @click="searchFor(item)">{{ item }}</button>
          </div>
        </div>

        <div class="search-discovery-block">
          <header>
            <span class="eyebrow">热门标签</span>
          </header>
          <div class="search-chip-row">
            <button v-for="tag in popularTags" :key="tag.name" type="button" class="tag" @click="searchTag(tag.name)">
              {{ tag.name }} <span class="tag-count">{{ tag.count }}</span>
            </button>
          </div>
          <p v-if="!popularTags.length" class="hint">还没有可以探索的标签。</p>
        </div>

        <div v-if="recentDocs.length" class="search-discovery-block">
          <header>
            <span class="eyebrow">最近更新</span>
          </header>
          <div class="doc-grid">
            <DocCard v-for="doc in recentDocs" :key="doc.id" :doc="doc" />
          </div>
        </div>

        <div class="search-hint">
          <Icon name="search" :size="24" />
          <p>试试搜索「封面」「Go」「知识管理」，或者按 <kbd>/</kbd> 或 <kbd>⌘K</kbd> 随时唤起快速搜索。</p>
        </div>
      </section>
      </template>
    </div>
  </div>
</template>
