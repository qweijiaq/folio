<script setup>
import { onMounted, ref } from 'vue'
import { api } from '../api/client'
import { toastError } from '../stores/toast'
import { usePageMeta } from '../composables/usePageMeta'
import EmptyState from '../components/EmptyState.vue'
import Icon from '../components/Icon.vue'
import { shortDate } from '../utils/format'
import '../styles/pages/collections.css'

// 策展合集：官方精选 + 读者合集列表。详情见 CollectionDetail。
const loading = ref(true)
const collections = ref([])
const total = ref(0)

usePageMeta(() => ({
  title: '策展',
  description: '按主题把文章、文档与媒体串起来，能一条路逛下去。',
  image: '/api/art/cover.png?seed=site-collections&kind=site',
  url: '/collections'
}))

onMounted(async () => {
  try {
    const data = await api.get('/collections', { pageSize: 30 })
    collections.value = data.items || []
    total.value = data.total || 0
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
})
</script>

<template>
  <div class="page list-page collections-page">
    <header class="page-hero container">
      <span class="eyebrow">策展</span>
      <div class="page-hero-row">
        <div>
          <h1>策展</h1>
          <p class="page-lede">按主题把文章、文档与媒体串起来，能一条路逛下去。</p>
        </div>
        <span class="page-count">{{ total }} 个</span>
      </div>
    </header>

    <div class="container">
      <div v-if="loading" class="resources-loading">正在加载…</div>
      <EmptyState v-else-if="!collections.length" icon="layers" title="还没有策展" description="官方精选与读者合集都会出现在这里。" />
      <div v-else class="collection-grid">
        <RouterLink v-for="col in collections" :key="col.id" :to="`/collections/${col.id}`" class="collection-card">
          <div class="collection-card-head">
            <Icon name="layers" :size="20" />
            <span v-if="col.official" class="collection-official">官方</span>
          </div>
          <h2 class="collection-title">{{ col.title }}</h2>
          <p v-if="col.description" class="collection-desc">{{ col.description }}</p>
          <div class="collection-meta">
            <span>{{ col.itemCount }} 项</span>
            <span>{{ col.owner?.nickname || col.owner?.username }}</span>
            <span>{{ shortDate(col.updatedAt) }}</span>
          </div>
        </RouterLink>
      </div>
    </div>
  </div>
</template>
