<script setup>
import { takeSearchResults, searchPageSize as pageSize } from '../router/pageData'
import HighlightText from '../components/HighlightText.vue'
import SectionSwitch from '../components/SectionSwitch.vue'
import SectionHeading from '../components/SectionHeading.vue'
import { computed, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { searchContent } from '../api/search'
import { api } from '../api/client'
import { toastError } from '../stores/toast'
import DocCard from '../components/DocCard.vue'
import DocCardSkeleton from '../components/DocCardSkeleton.vue'
import EmptyState from '../components/EmptyState.vue'
import Icon from '../components/Icon.vue'
import Pagination from '../components/Pagination.vue'
import { usePageMeta } from '../composables/usePageMeta'
import { useGuardedAsync } from '../composables/useRequest'
import { SEARCHABLE_KINDS, kindLabel } from '../utils/kinds'
import '../styles/pages/docs.css'
import '../styles/pages/site-misc.css'

const route = useRoute()
const router = useRouter()
const { run: guardedRun, abort } = useGuardedAsync()
const groupRequest = useGuardedAsync()

const query = ref(String(route.query.q || ''))
const tab = ref('all')
// 页码以 URL 为唯一事实源，翻页写 route.query.page 后由 watch 统一触发。
const page = computed(() => Number(route.query.page) || 1)
const initial = takeSearchResults(route)
const items = ref([])
const total = ref(0)
const counts = reactive({ all: 0, article: 0, doc: 0 })
// 搜索页签：覆盖全部内容型 kind；计数为 0 的页签不渲染，避免一排空页签。
const SEARCH_TABS = SEARCHABLE_KINDS.map((kind) => ({ key: kind, label: kindLabel(kind) }))
const visibleTabs = computed(() => SEARCH_TABS.filter((item) => (counts[item.key] || 0) > 0))
const relatedTags = ref([])
// 全站分组结果：内容、项目与合集各成一组，一眼看清命中哪些类型。
const groups = ref([])
const groupPage = ref(1)
const groupSize = ref(6)
const groupBusy = ref(false)
const resourceTab = computed(() => ['project', 'series'].includes(tab.value))
const displayedGroups = computed(() => resourceTab.value
  ? groups.value.filter(group => group.key === tab.value)
  : tab.value === 'all' && page.value === 1 ? groups.value : [])
const resultCount = computed(() => counts.all + groups.value.reduce((sum, group) => sum + group.total, 0))
const loading = ref(false)
const searched = ref(false)

const keyword = computed(() => String(route.query.q || '').trim())
const activeTag = computed(() => String(route.query.tag || '').trim())
const label = computed(() => activeTag.value || keyword.value)

usePageMeta(() => ({
  title: label.value ? `搜索：${label.value}` : '搜索',
  description: '在知微的文章、文档、问答、项目与合集中搜索。',
  noindex: true,
  url: '/search'
}))

// 分组只跟关键词相关。切换类型和翻页时不拆掉已有分组，也不重复请求。
watch(keyword, (q) => {
  groupPage.value = 1
  groupBusy.value = false
  groupRequest.abort()
  groups.value = []
  if (q) loadResources()
}, { immediate: true })

async function loadResources(next = 1) {
  const q = keyword.value
  if (!q) return
  groupBusy.value = true
  const { stale, value, error } = await groupRequest.run(({ signal }) =>
    initial(1, () => api.get('/search/all', { q, resources: 1, group: tab.value, page: next }, { signal }))
  )
  if (stale) return
  groupBusy.value = false
  if (error) return toastError(error)
  groupPage.value = next
  groupSize.value = value.pageSize || 6
  groups.value = (value.groups || []).filter(group => group.key !== 'document')
}

// run 执行搜索并更新结果。
async function run() {
  if (resourceTab.value) {
    abort()
    loading.value = false
    return
  }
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
    initial(0, () => searchContent({ q: keyword.value, tag: activeTag.value, kind: tab.value, page: page.value, pageSize }, signal))
  )
  if (stale) return
  loading.value = false
  if (error) return toastError(error)
  items.value = value.items || []
  total.value = value.total || 0
  Object.assign(counts, { all: 0, article: 0, doc: 0 }, value.counts || {})
  // 过滤 rating:5 / type:book 这类内部系统标签：它们不是读者会搜的词，泄漏出来满是机器味。
  relatedTags.value = (value.tags || []).filter((tag) => !tag.name?.includes(':'))
}

// URL 里只保留 page>1；返回 false 表示目标与当前 query 相同（watch 不会触发，需自行 run）。
function applyQuery(next, { replace = false } = {}) {
  const query = { ...next }
  if (query.page === undefined || query.page === null || Number(query.page) <= 1) delete query.page
  const same = JSON.stringify(query) === JSON.stringify(route.query)
  if (!same) (replace ? router.replace : router.push)({ name: 'search', query })
  return same
}

// submit 提交搜索关键词。
function submit() {
  const value = query.value.trim()
  if (!value) return
  if (keyword.value === value && !activeTag.value) {
    if (applyQuery(route.query, { replace: true })) run()
  } else {
    applyQuery({ q: value })
  }
}

// setTab 切换搜索结果类型。
function setTab(value) {
  if (tab.value === value) return
  tab.value = value
  if (groupBusy.value || groupPage.value > 1) loadResources()
  // 切 tab 回第一页：URL 里有 page 就交给 watch，否则直接跑一次。
  if (applyQuery({ ...route.query, page: undefined }, { replace: true })) run()
}

// changePage 切换搜索结果分页。
function changePage(value) {
  applyQuery({ ...route.query, page: value }, { replace: true })
  document.querySelector('.search-results')?.scrollIntoView({ behavior: 'smooth', block: 'start' })
}

// searchTag 以标签作为关键词搜索。
function searchTag(name) {
  router.push({ name: 'search', query: { tag: name } })
}

// clearSearch 清空搜索词与结果。
function clearSearch() {
  query.value = ''
  router.push({ name: 'search' })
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

</script>

<template>
  <div class="page search-page">
    <SectionHeading title="搜索" seal="寻章" />
    <SectionSwitch search :keyword="query.trim()" />
    <div class="search-hero container">
      <form class="search-form" @submit.prevent="submit">
        <Icon name="search" :size="20" />
        <input v-model="query" type="search" placeholder="输入标题、摘要、正文或标签…" aria-label="搜索" />
        <button class="btn btn-primary" type="submit">搜索</button>
      </form>
      <p v-if="searched" class="search-summary">
        <template v-if="activeTag">标签「{{ activeTag }}」相关的内容共 <strong>{{ counts.all }}</strong> 条</template>
        <template v-else>与「{{ keyword }}」相关的内容共 <strong>{{ resultCount }}</strong> 条</template>
        <span class="search-sort-hint">{{ keyword ? '按相关度排序' : '按更新时间排序' }}</span>
      </p>
    </div>

    <div class="container">
      <div v-if="searched" class="tabs">
        <button type="button" :class="{ active: tab === 'all' }" @click="setTab('all')">全部 <span>{{ resultCount }}</span></button>
        <button
          v-for="item in visibleTabs"
          :key="item.key"
          type="button"
          :class="{ active: tab === item.key }"
          @click="setTab(item.key)"
        >
          {{ item.label }} <span>{{ counts[item.key] }}</span>
        </button>
        <button v-for="group in groups" :key="group.key" type="button" :class="{ active: tab === group.key }" @click="setTab(group.key)">
          {{ group.label }} <span>{{ group.total }}</span>
        </button>
      </div>

      <div v-if="searched && relatedTags.length" class="search-related-tags">
        <span>相关标签</span>
        <button v-for="tag in relatedTags" :key="tag.name" type="button" class="tag" @click="searchTag(tag.name)">
          {{ tag.name }} <span class="tag-count">{{ tag.count }}</span>
        </button>
      </div>

      <!-- 全站分组结果：命中哪些资源类型一目了然，每类前几条 + 查看全部。 -->
      <section v-if="searched && displayedGroups.length" class="search-groups">
        <div v-for="group in displayedGroups" :key="group.key" class="search-group">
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
                <strong><HighlightText :text="item.title" :query="keyword" /></strong>
                <span v-if="item.summary">{{ item.summary }}</span>
              </span>
            </component>
          </div>
          <button v-if="!resourceTab && group.total > groupSize" class="text-link search-group-more" type="button" @click="setTab(group.key)">查看全部{{ group.label }}</button>
          <Pagination v-if="resourceTab && group.total > groupSize" :page="groupPage" :total="group.total" :page-size="groupSize" @change="loadResources" />
        </div>
      </section>

      <section v-if="!resourceTab" class="search-results" :aria-busy="loading">
        <div v-if="loading && !items.length && !groups.length" class="doc-grid">
          <DocCardSkeleton v-for="i in 4" :key="i" />
        </div>
        <EmptyState
          v-else-if="searched && !loading && !groupBusy && !total && (!groups.length || tab !== 'all')"
          icon="search"
          title="没有找到相关内容"
          :description="activeTag ? '这个标签下暂时没有内容。' : '试试更短的关键词。'"
        >
          <button class="btn btn-ghost btn-sm" type="button" @click="clearSearch">重新搜索</button>
        </EmptyState>
        <div v-else-if="searched && items.length" class="doc-grid">
          <DocCard v-for="doc in items" :key="`${doc.kind}-${doc.id}`" :doc="doc" :highlight="keyword" />
        </div>
        <Pagination v-if="searched && total > pageSize" :page="page" :total="total" :page-size="pageSize" @change="changePage" />
      </section>

      <section v-if="!searched" class="search-discovery">
        <div class="search-hint">
          <Icon name="search" :size="24" />
          <p>按 <kbd>/</kbd> 或 <kbd>⌘K</kbd> 打开快捷搜索。</p>
        </div>
      </section>
    </div>
  </div>
</template>
