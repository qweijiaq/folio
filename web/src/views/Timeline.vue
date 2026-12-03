<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../api/client'
import { toastError } from '../stores/toast'
import EmptyState from '../components/EmptyState.vue'
import Icon from '../components/Icon.vue'
import { usePageMeta } from '../composables/usePageMeta'
import { useGuardedAsync } from '../composables/useRequest'
import '../styles/pages/site-misc.css'

usePageMeta(() => ({
  title: '时间线',
  description: '按时间回看知微已经发布的文章和文档。',
  image: '/api/art/cover.png?seed=timeline&kind=site',
  url: '/timeline',
  jsonLd: {
    '@context': 'https://schema.org',
    '@type': 'CollectionPage',
    name: '知微 · 时间线',
    description: '按时间回看知微已经发布的文章和文档。',
    url: window.location.origin + '/timeline'
  }
}))

const PAGE_SIZE = 30
const { run: guardedRun } = useGuardedAsync()
// 最近一次 load 的模式（'reset' | 'more'）：stale 返回时据此判断加载标志归属，
// 同标志由同模式的最新请求收尾，旧请求不得越权清理。
let latestMode = null
const kind = ref('all')
const items = ref([])
const total = ref(0)
const page = ref(1)
const loading = ref(true)
const loadingMore = ref(false)

const kindLabels = { article: '文章', doc: '文档' }
const filterOptions = [
  { value: 'all', label: '全部' },
  { value: 'article', label: '文章' },
  { value: 'doc', label: '文档' }
]

const groups = computed(() => {
  const years = []
  const yearMap = new Map()
  for (const item of items.value) {
    const date = new Date(item.publishedAt || item.createdAt)
    if (Number.isNaN(date.getTime())) continue
    const year = date.getFullYear()
    const month = date.getMonth() + 1
    let yearGroup = yearMap.get(year)
    if (!yearGroup) {
      yearGroup = { year, months: [], monthMap: new Map() }
      yearMap.set(year, yearGroup)
      years.push(yearGroup)
    }
    let monthGroup = yearGroup.monthMap.get(month)
    if (!monthGroup) {
      monthGroup = { month, items: [] }
      yearGroup.monthMap.set(month, monthGroup)
      yearGroup.months.push(monthGroup)
    }
    monthGroup.items.push({
      ...item,
      date,
      dateTime: date.toISOString(),
      day: String(date.getDate()).padStart(2, '0'),
      month: String(month).padStart(2, '0')
    })
  }
  return years
})

const hasMore = computed(() => items.value.length < total.value)

function docLink(item) {
  return `/${item.kind === 'doc' ? 'docs' : 'articles'}/${item.id}`
}

async function load(reset = false) {
  const mode = reset ? 'reset' : 'more'
  latestMode = mode
  if (reset) {
    page.value = 1
    items.value = []
    loading.value = true
  } else {
    loadingMore.value = true
  }
  // 守卫：切筛选（reset）会取消在途的“加载更多”，但已成功的页数据保持不清空；
  // 追加页失败只弹提示，items 不动。
  const { stale, value, error } = await guardedRun(({ signal }) =>
    api.get(
      '/timeline',
      {
        kind: kind.value === 'all' ? '' : kind.value,
        page: page.value,
        pageSize: PAGE_SIZE
      },
      { signal }
    )
  )
  if (stale) {
    // 与其他守卫点一致：先判 stale 再清标志。被 abort 的旧 reset 若在这里直接清
    // loading，会关掉新 reset 刚置起的加载态；但最新请求若是另一种模式（不会清
    // 本标志），则需兜底清理，避免加载态悬挂。
    if (mode !== latestMode) {
      if (reset) loading.value = false
      else loadingMore.value = false
    }
    return
  }
  if (reset) loading.value = false
  else loadingMore.value = false
  if (error) return toastError(error)
  items.value = reset ? value.items || [] : [...items.value, ...(value.items || [])]
  total.value = value.total || 0
}

function changeKind(value) {
  if (kind.value === value) return
  kind.value = value
  load(true)
}

function loadMore() {
  if (loadingMore.value || !hasMore.value) return
  page.value += 1
  load(false)
}

onMounted(() => load(true))
</script>

<template>
  <div class="page timeline-page">
    <header class="page-hero container">
      <span class="eyebrow">时间线 · 归档</span>
      <h1>文章和文档，按时间排在一起</h1>
      <p class="page-lede">这里按发布时间倒序收拢所有公开内容。可以切换文章或文档，也可以顺着年份慢慢往回翻。</p>
    </header>

    <div class="container timeline-shell">
      <div class="timeline-toolbar">
        <div class="segmented timeline-filter" role="group" aria-label="筛选时间线内容">
          <button
            v-for="option in filterOptions"
            :key="option.value"
            type="button"
            :class="{ active: kind === option.value }"
            @click="changeKind(option.value)"
          >
            {{ option.label }}
          </button>
        </div>
        <span class="timeline-total">{{ total }} 条公开内容</span>
      </div>

      <p v-if="loading" class="muted loading-line">正在整理时间线…</p>
      <EmptyState
        v-else-if="!items.length"
        icon="clock"
        title="时间线还是空的"
        description="发布第一篇文章或文档后，它会按时间出现在这里。"
      >
        <RouterLink to="/articles" class="btn btn-ghost btn-sm">先看看文章</RouterLink>
      </EmptyState>

      <div v-else class="timeline-list">
        <section v-for="yearGroup in groups" :key="yearGroup.year" class="timeline-year-block">
          <header class="timeline-year">
            <h2>{{ yearGroup.year }}</h2>
            <span>{{ yearGroup.months.reduce((sum, month) => sum + month.items.length, 0) }} 条</span>
          </header>

          <div v-for="monthGroup in yearGroup.months" :key="`${yearGroup.year}-${monthGroup.month}`" class="timeline-month-block">
            <!-- 月份是日期分隔标签（12px 的小字），不是层级标题：用 <p> 才不会在
                 大纲里出现"12px 的 h3 排在 19.2px 的 h3 之上"这种字号倒挂。 -->
            <p class="timeline-month">{{ String(monthGroup.month).padStart(2, '0') }} 月</p>

            <article v-for="item in monthGroup.items" :key="item.id" class="timeline-entry">
              <time class="timeline-date" :datetime="item.dateTime">
                <strong>{{ item.day }}</strong>
              </time>
              <span class="timeline-node" aria-hidden="true" />
              <div class="timeline-body">
                <div class="timeline-meta">
                  <span class="timeline-kind" :class="`timeline-kind--${item.kind}`">{{ kindLabels[item.kind] }}</span>
                  <span v-if="item.author?.nickname">{{ item.author.nickname }}</span>
                  <span v-if="item.viewCount">{{ item.viewCount }} 阅读</span>
                </div>
                <h3><RouterLink :to="docLink(item)">{{ item.title }}</RouterLink></h3>
                <p v-if="item.abstract">{{ item.abstract }}</p>
                <div v-if="item.tags?.length" class="timeline-tags">
                  <span v-for="tag in item.tags.slice(0, 4)" :key="tag">#{{ tag }}</span>
                </div>
              </div>
            </article>
          </div>
        </section>
      </div>

      <div v-if="hasMore" class="timeline-more">
        <button class="btn btn-ghost" type="button" :disabled="loadingMore" @click="loadMore">
          {{ loadingMore ? '加载中…' : '加载更多' }}
          <Icon v-if="!loadingMore" name="chevronDown" :size="15" />
        </button>
      </div>
    </div>
  </div>
</template>
