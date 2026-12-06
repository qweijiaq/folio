<script setup>
import { onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import { toastError } from '../stores/toast'
import { formatNumber, shortDate } from '../utils/format'
import EmptyState from '../components/EmptyState.vue'
import LearningPath from '../components/LearningPath.vue'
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
// 视图切换：默认保持现有列表，路径是可选项。localStorage 记住上次选择。
const view = ref(localStorage.getItem('folio.series.view') === 'path' ? 'path' : 'list')
const history = ref([])

function setView(next) {
  view.value = next
  localStorage.setItem('folio.series.view', next)
  if (next === 'path' && auth.user) loadHistory()
}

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

async function load() {
  loading.value = true
  notFound.value = false
  try {
    const data = await api.get(`/series/${route.params.id}`)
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
  if (view.value === 'path') loadHistory()
})
watch(() => route.params.id, load)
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
        <p class="series-lede">{{ series.description || '这个合集还没有写介绍。' }}</p>
        <div class="series-view-toggle" role="tablist" aria-label="合集视图">
          <button type="button" role="tab" class="series-view-btn" :class="{ 'is-active': view === 'list' }" :aria-selected="view === 'list'" @click="setView('list')">列表</button>
          <button type="button" role="tab" class="series-view-btn" :class="{ 'is-active': view === 'path' }" :aria-selected="view === 'path'" @click="setView('path')">路径</button>
        </div>
        <div class="series-meta">
          <RouterLink :to="`/u/${series.author?.username}`" class="byline-author">
            <span>{{ series.author?.nickname }}</span>
          </RouterLink>
          <span>·</span>
          <span>{{ series.count }} 篇文章</span>
          <span>·</span>
          <span>更新于 {{ shortDate(series.updatedAt) }}</span>
        </div>
      </header>

      <div class="container series-article-list">
        <EmptyState v-if="!items.length && view === 'list'" icon="edit" title="合集还是空的" description="把文章归入这个合集后，会按合集内排序显示。" />
        <LearningPath v-if="view === 'path' && items.length" :items="items" :history="history" />
        <template v-if="view === 'list'">
        <RouterLink v-for="(item, index) in items" :key="item.id" :to="`/articles/${item.id}`" class="series-article">
          <span class="series-index">{{ String(index + 1).padStart(2, '0') }}</span>
          <div class="series-article-main">
            <h2>{{ item.title }}</h2>
            <p>{{ item.abstract }}</p>
            <div class="series-article-meta">
              <span>{{ shortDate(item.publishedAt || item.createdAt) }}</span>
              <span>{{ formatNumber(item.viewCount) }} 阅读</span>
              <TagPill v-for="tag in item.tags?.slice(0, 2) || []" :key="tag" :name="tag" />
            </div>
          </div>
          <Icon name="arrowRight" :size="18" />
        </RouterLink>
        </template>
      </div>
    </template>
  </div>
</template>
