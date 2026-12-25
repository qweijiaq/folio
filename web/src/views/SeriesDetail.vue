<script setup>
import { pageData } from '../router/pageData'
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import { toastError } from '../stores/toast'
import { formatNumber, shortDate } from '../utils/format'
import EmptyState from '../components/EmptyState.vue'
import { seriesProgress } from '../utils/seriesProgress'
import { auth } from '../stores/auth'
import Icon from '../components/Icon.vue'
import TagPill from '../components/TagPill.vue'
import { usePageMeta } from '../composables/usePageMeta'
import '../styles/pages/site-misc.css'

const route = useRoute()
const router = useRouter()
const series = ref(null)
const items = ref([])
const loading = ref(true)
const notFound = ref(false)
const history = ref([])
const progress = computed(() => seriesProgress(items.value, history.value))
const progressPct = computed(() => (progress.value.total ? Math.round((progress.value.read / progress.value.total) * 100) : 0))

// loadHistory 加载系列阅读进度。
async function loadHistory() {
  if (!auth.user) return
  try {
    const data = await api.get('/me/history', { pageSize: 50 })
    history.value = data.items || []
  } catch {
    history.value = []
  }
}

usePageMeta(() => {
  // 合集不存在时既不给自指 canonical，也不让收录。
  if (notFound.value) {
    return { title: '合集不存在', description: '合集可能已删除或还没有公开。', noindex: true }
  }
  return {
    title: series.value?.title || '合集',
    description: series.value?.description || '知微文章合集',
    image: series.value ? `/api/art/cover.png?seed=series-${series.value.id}&kind=site` : '/api/art/cover.png?seed=series&kind=site',
    url: series.value ? `/series/${series.value.id}` : '/series',
    type: 'website'
  }
})

// load 加载系列详情及文档列表。
async function load() {
  loading.value = true
  notFound.value = false
  try {
    const data = await pageData(route)
    series.value = data.series
    items.value = data.items || []
  } catch (err) {
    if (err.status === 404) notFound.value = true
    else toastError(err)
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  load()
  if (auth.user) loadHistory()
})
watch(() => auth.user, (user) => {
  if (user) loadHistory()
})
</script>

<template>
  <div class="page series-detail-page">
    <div v-if="loading" class="container page-loading"><p class="muted">正在读取合集…</p></div>
    <div v-else-if="notFound" class="container page-loading">
      <EmptyState icon="layers" title="合集不存在" description="它可能被删除或还没有公开。">
        <RouterLink to="/series" class="btn btn-ghost btn-sm">返回合集</RouterLink>
      </EmptyState>
    </div>
    <template v-else-if="series">
      <header class="series-hero container">
        <RouterLink to="/series" class="eyebrow"><Icon name="arrowLeft" :size="13" /> 全部合集</RouterLink>
        <h1>{{ series.title }}</h1>
        <p v-if="series.description" class="series-lede">{{ series.description }}</p>
        <div class="series-meta">
          <RouterLink :to="`/u/${series.author?.username}`" class="byline-author">
            <span>{{ series.author?.nickname }}</span>
          </RouterLink>
          <span>{{ series.count }} 篇文章</span>
          <span>更新于 {{ shortDate(series.updatedAt) }}</span>
        </div>
        <div v-if="items.length" class="series-progress">
          <div class="series-progress-main">
            <span class="series-progress-label">已读 {{ progress.read }} / {{ progress.total }}</span>
            <span class="series-progress-track" role="progressbar" :aria-valuenow="progress.read" aria-valuemin="0" :aria-valuemax="progress.total" :aria-label="`合集阅读进度：已读 ${progress.read} / ${progress.total}`">
              <span class="series-progress-fill" :style="{ width: `${progressPct}%` }"></span>
            </span>
          </div>
          <RouterLink :to="`/articles/${progress.nextId}`" class="btn btn-primary btn-sm series-progress-cta">
            {{ progress.allRead ? '从头再读' : progress.read > 0 ? '继续阅读' : '开始阅读' }}
            <Icon name="arrowRight" :size="14" />
          </RouterLink>
        </div>
      </header>

      <div class="container series-article-list">
        <EmptyState v-if="!items.length" icon="edit" title="合集还是空的" description="把文章归入这个合集后，会按合集内排序显示。" />
        <RouterLink v-for="(item, index) in items" :key="item.id" :to="`/articles/${item.id}`" class="series-article" :class="{ 'is-next': progress.read > 0 && !progress.allRead && item.id === progress.nextId }">
          <span class="series-index">{{ String(index + 1).padStart(2, '0') }}</span>
          <div class="series-article-main">
            <h2>{{ item.title }}<span v-if="progress.read > 0 && !progress.allRead && item.id === progress.nextId" class="series-resume">接着读</span></h2>
            <p>{{ item.abstract }}</p>
            <div class="series-article-meta">
              <span>{{ shortDate(item.publishedAt || item.createdAt) }}</span>
              <span>{{ formatNumber(item.viewCount) }} 阅读</span>
              <TagPill v-for="tag in item.tags?.slice(0, 2) || []" :key="tag" :name="tag" />
            </div>
          </div>
          <Icon name="arrowRight" :size="18" />
        </RouterLink>
      </div>
    </template>
  </div>
</template>
