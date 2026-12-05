<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import { toastError } from '../stores/toast'
import { usePageMeta } from '../composables/usePageMeta'
import MarkdownView from '../components/MarkdownView.vue'
import EmptyState from '../components/EmptyState.vue'
import Icon from '../components/Icon.vue'
import { ratingFromTags } from '../utils/media'
import '../styles/pages/resources.css'

// 书单/影音清单：四类 tab（书/影/音/播客）+ 手绘星级。
// 评分约定：tags 中的 rating:1..5；无效值（0、6、非整数）不渲染星星。
const route = useRoute()
const router = useRouter()

const categories = [
  { key: '', label: '全部' },
  { key: 'book', label: '书' },
  { key: 'movie', label: '影' },
  { key: 'music', label: '音乐' },
  { key: 'podcast', label: '播客' }
]

const items = ref([])
const loading = ref(true)

const activeCategory = computed(() => {
  const c = String(route.query.category || '')
  return categories.some((x) => x.key === c) ? c : ''
})

usePageMeta(() => ({
  title: '书单影音',
  description: '读过的书、看过的片、听过的播客，带评分与短评。',
  image: '/api/art/cover.png?seed=site-reading&kind=site',
  url: '/reading'
}))

function ratingOf(tags) {
  return ratingFromTags(tags)
}

async function load() {
  loading.value = true
  try {
    const data = await api.get('/reading', {
      category: activeCategory.value || undefined,
      pageSize: 50
    })
    items.value = data.items || []
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
}

function setCategory(key) {
  router.replace({ query: key ? { category: key } : {} })
}

watch(() => route.query.category, load)
onMounted(load)
</script>

<template>
  <div class="page list-page resources-page">
    <header class="page-hero container">
      <span class="eyebrow">消费</span>
      <div class="page-hero-row">
        <div>
          <h1>书单影音</h1>
          <p class="page-lede">读过的书、看过的片、听过的播客，带评分与短评。</p>
        </div>
        <span class="page-count">{{ items.length }} 项</span>
      </div>
    </header>

    <div class="container">
      <div class="reading-tabs" role="tablist" aria-label="清单分类">
        <button
          v-for="cat in categories"
          :key="cat.key"
          type="button"
          class="reading-tab"
          :class="{ 'is-active': activeCategory === cat.key }"
          role="tab"
          :aria-selected="activeCategory === cat.key"
          @click="setCategory(cat.key)"
        >
          {{ cat.label }}
        </button>
      </div>

      <div v-if="loading" class="resources-loading">正在加载…</div>
      <EmptyState v-else-if="!items.length" icon="book" title="清单还是空的" description="记录在读的书与看过的片，慢慢会攒成一条时间线。" />
      <div v-else class="reading-list">
        <article v-for="item in items" :key="item.id" class="reading-card">
          <div class="reading-head">
            <h2 class="reading-title">{{ item.title }}</h2>
            <span v-if="ratingOf(item.tags)" class="reading-stars" :aria-label="`评分 ${ratingOf(item.tags)} 星`">
              <Icon v-for="n in ratingOf(item.tags)" :key="n" name="star" :size="15" />
            </span>
          </div>
          <p v-if="item.abstract" class="reading-abstract">{{ item.abstract }}</p>
          <details v-if="item.content" class="reading-detail">
            <summary>展开短评</summary>
            <MarkdownView :source="item.content" />
          </details>
        </article>
      </div>
    </div>
  </div>
</template>
