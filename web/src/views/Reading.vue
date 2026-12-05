<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import { toastError } from '../stores/toast'
import { usePageMeta } from '../composables/usePageMeta'
import EmptyState from '../components/EmptyState.vue'
import Pagination from '../components/Pagination.vue'
import Icon from '../components/Icon.vue'
import { createAnswerRenderer } from '../utils/asyncView'
import { ratingFromTags } from '../utils/media'
import { resourceCrumbs } from '../data/siteMenu'
import PageBreadcrumb from '../components/PageBreadcrumb.vue'
import '../styles/pages/resources.css'

// 短评才需要 Markdown 渲染器（188K raw / 75K gz，含 markdown-it + highlight.js）。
// 卡片首屏只展示标题/评分/摘要，短评收在 <details> 里，这里按需加载：
// 展开时才拉 chunk 并挂载（进模块缓存后，后续展开不再请求）。
// chunk 拉取失败时按条目降级到错误态，重试 / 折叠再展开会重新 import。
const reviews = createAnswerRenderer({ loader: () => import('../components/MarkdownView.vue') })

// 书单/影音清单：四类 tab（书/影/音/播客）+ 手绘星级。
// 评分约定：tags 中的 rating:1..5；无效值（0、6、非整数）不渲染星星。
// 分类与页码都放 URL：刷新、分享、回退都能回到同一屏。
const PAGE_SIZE = 20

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
const total = ref(0)
const loading = ref(true)

const activeCategory = computed(() => {
  const c = String(route.query.category || '')
  return categories.some((x) => x.key === c) ? c : ''
})
const page = computed(() => Math.max(1, Number(route.query.page) || 1))
const crumbs = resourceCrumbs('/reading')

// 展开过短评的条目才挂 MarkdownView：收起状态下不下载渲染器。
// 记录只增不减：首次展开后组件留在 <details> 里由浏览器隐藏，收起再展开是瞬时的；
// 换分类/翻页时整批清空（新列表的 <details> 都是收起的）。
const opened = reactive(new Set())
function onToggle(id, event) {
  if (event.target.open) {
    // 上次加载失败过就换新定义：再展开一次就是一次重试。
    reviews.recoverOnExpand(id)
    opened.add(id)
  }
}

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
  opened.clear()
  try {
    const data = await api.get('/reading', {
      category: activeCategory.value || undefined,
      page: page.value,
      pageSize: PAGE_SIZE
    })
    items.value = data.items || []
    total.value = data.total || 0
    // 筛选或删改后当前页可能空掉：回退一页，别停在空白页。
    if (!items.value.length && page.value > 1 && total.value > 0) {
      changePage(page.value - 1)
    }
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
}

// 切分类必须回第 1 页：否则第 3 页 + 只有 1 页的分类会直接空屏。
function setCategory(key) {
  router.replace({ query: key ? { category: key } : {} })
}

function changePage(p) {
  const query = { ...route.query }
  if (p > 1) query.page = String(p)
  else delete query.page
  router.replace({ query })
  window.scrollTo({ top: 0, behavior: 'smooth' })
}

// 分类与页码合成一个 watcher：切分类会同时清掉 page，两条 watcher 会重复请求一次。
watch(() => [activeCategory.value, page.value], load)
onMounted(load)
</script>

<template>
  <div class="page list-page resources-page">
    <header class="page-hero container">
      <PageBreadcrumb :items="crumbs" />
      <span class="eyebrow">消费</span>
      <div class="page-hero-row">
        <div>
          <h1>书单影音</h1>
          <p class="page-lede">读过的书、看过的片、听过的播客，带评分与短评。</p>
        </div>
        <span class="page-count">{{ total }} 项</span>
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
          <details v-if="item.content" class="reading-detail" @toggle="onToggle(item.id, $event)">
            <summary>展开短评</summary>
            <component :is="reviews.get(item.id)" v-if="opened.has(item.id)" :source="item.content" />
          </details>
        </article>
      </div>
      <Pagination v-if="!loading" :page="page" :total="total" :page-size="PAGE_SIZE" @change="changePage" />
    </div>
  </div>
</template>
