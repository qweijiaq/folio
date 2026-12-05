<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../api/client'
import { toastError } from '../stores/toast'
import { usePageMeta } from '../composables/usePageMeta'
import MarkdownView from '../components/MarkdownView.vue'
import EmptyState from '../components/EmptyState.vue'
import Icon from '../components/Icon.vue'
import '../styles/pages/resources.css'

// 问答 FAQ：分类标签（tags）筛选 + 折叠面板，答案默认收起，支持键盘 Enter/Space。
const items = ref([])
const loading = ref(true)
const activeTag = ref('')

usePageMeta(() => ({
  title: '问答',
  description: '这个站的常见问题与回答，也会作为站内 AI 问答的语料。',
  image: '/api/art/cover.png?seed=site-faq&kind=site',
  url: '/faq'
}))

const tags = computed(() => {
  const counts = new Map()
  for (const item of items.value) {
    for (const tag of item.tags || []) counts.set(tag, (counts.get(tag) || 0) + 1)
  }
  return [...counts.entries()].map(([name, count]) => ({ name, count })).slice(0, 16)
})

const visible = computed(() =>
  activeTag.value ? items.value.filter((i) => (i.tags || []).includes(activeTag.value)) : items.value
)

onMounted(async () => {
  try {
    const data = await api.get('/faq', { pageSize: 50 })
    items.value = data.items || []
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
})
</script>

<template>
  <div class="page list-page resources-page">
    <header class="page-hero container">
      <span class="eyebrow">问答</span>
      <div class="page-hero-row">
        <div>
          <h1>问答</h1>
          <p class="page-lede">这个站的常见问题与回答，也会作为站内 AI 问答的语料。</p>
        </div>
        <span class="page-count">{{ visible.length }} 问</span>
      </div>
    </header>

    <div class="container">
      <div v-if="tags.length" class="filter-tags faq-tags">
        <button type="button" class="tag" :class="{ 'tag--active': !activeTag }" @click="activeTag = ''">全部</button>
        <button
          v-for="tag in tags"
          :key="tag.name"
          type="button"
          class="tag"
          :class="{ 'tag--active': activeTag === tag.name }"
          @click="activeTag = tag.name"
        >
          {{ tag.name }}<span class="tag-count">{{ tag.count }}</span>
        </button>
      </div>

      <div v-if="loading" class="resources-loading">正在加载…</div>
      <EmptyState v-else-if="!visible.length" icon="info" title="还没有问答" description="把高频问题整理进来，读者和 AI 都能用上。" />
      <div v-else class="faq-list">
        <details v-for="item in visible" :key="item.id" class="faq-item">
          <summary class="faq-question">
            <Icon name="chevronRight" :size="16" class="faq-caret" />
            <span>{{ item.title }}</span>
          </summary>
          <div class="faq-answer">
            <MarkdownView :source="item.content" />
          </div>
        </details>
      </div>
    </div>
  </div>
</template>
