<script setup>
import { pageData } from '../router/pageData'
import { useRoute } from 'vue-router'
import SectionSwitch from '../components/SectionSwitch.vue'
import SectionHeading from '../components/SectionHeading.vue'
import { onMounted, ref } from 'vue'
import { toastError } from '../stores/toast'
import { dateTimeShort, timeAgo } from '../utils/format'
import EmptyState from '../components/EmptyState.vue'
import Icon from '../components/Icon.vue'
import { usePageMeta } from '../composables/usePageMeta'
import '../styles/pages/site-misc.css'

usePageMeta(() => ({
  title: '合集',
  description: '按合集顺序阅读知微的文章。',
  image: '/api/art/cover.png?seed=series&kind=site',
  url: '/series'
}))

const route = useRoute()
const series = ref([])
const loading = ref(true)

onMounted(async () => {
  try {
    const data = await pageData(route)
    series.value = data.items || []
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
})
</script>

<template>
  <div class="page series-page">
    <SectionHeading title="文章" seal="文集" />
    <SectionSwitch />

    <div class="container">
      <p v-if="loading" class="muted loading-line">正在整理合集…</p>
      <EmptyState
        v-else-if="!series.length"
        icon="layers"
        title="还没有合集"
        description="写文章时可以把文章归入合集，合集会出现在这里。"
      >
        <RouterLink to="/articles" class="btn btn-ghost btn-sm">先读几篇文章</RouterLink>
      </EmptyState>
      <div v-else class="series-grid">
        <RouterLink v-for="item in series" :key="item.id" :to="`/series/${item.id}`" class="series-card">
          <header>
            <span class="series-author">@{{ item.author?.nickname || '作者' }}</span>
            <span class="series-count">{{ item.count }} 篇</span>
          </header>
          <h2>{{ item.title }}</h2>
          <p>{{ item.description || '这个合集还没有写介绍。' }}</p>
          <footer>
            <time :datetime="item.updatedAt" :title="dateTimeShort(item.updatedAt)">{{ timeAgo(item.updatedAt) }}更新</time>
            <Icon name="arrowRight" :size="16" />
          </footer>
        </RouterLink>
      </div>
    </div>
  </div>
</template>
