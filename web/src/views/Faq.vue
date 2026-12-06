<script setup>
import { computed, nextTick, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import { toastError } from '../stores/toast'
import { usePageMeta } from '../composables/usePageMeta'
import EmptyState from '../components/EmptyState.vue'
import Pagination from '../components/Pagination.vue'
import Icon from '../components/Icon.vue'
import { createAnswerRenderer } from '../utils/asyncView'
import { resourceCrumbs } from '../data/siteMenu'
import PageBreadcrumb from '../components/PageBreadcrumb.vue'
import { faqAnchor } from '../utils/citations'
import { auth } from '../stores/auth'
import '../styles/pages/resources.css'

// Markdown 渲染器含 markdown-it + highlight.js，整包 188K raw / 75K gz：
// 本页首屏只需要标题，答案一律收在 <details> 里，因此改成按需加载——
// 展开某条时才拉 chunk 并挂载（chunk 进模块缓存，之后展开都是同步的）。
// 每条答案一个定义：chunk 拉取失败时不至于一条坏答案连累整页，且重试/折叠再展开
// 能换新定义重新 import（见 utils/asyncView.js 的注释）。
const answers = createAnswerRenderer({ loader: () => import('../components/MarkdownView.vue') })

// 问答 FAQ：分类标签（tags）筛选 + 折叠面板，答案默认收起，支持键盘 Enter/Space。
// 筛选与分页都交服务端：标签计数来自全量 facet，不会只统计当前页。
// 筛选状态与页码都放 URL，刷新/分享能回到同一屏。
const PAGE_SIZE = 20

const route = useRoute()
const router = useRouter()

const items = ref([])
const total = ref(0)
const tagFacet = ref([])
const loading = ref(true)

const activeTag = computed(() => String(route.query.tag || ''))
const page = computed(() => Math.max(1, Number(route.query.page) || 1))
// 展开过的条目才挂 MarkdownView：折叠时连组件带渲染都省掉，首屏不会为了
// 20 条收起状态的答案去下载 188K 的渲染器。记录只增不减（首次展开后组件留在
// <details> 里由浏览器隐藏），换页/切标签时整批清空——新列表的 <details> 都是
// 收起的，留着旧记录只会让下一轮展开前的状态不可信。
const opened = reactive(new Set())
function onToggle(id, event) {
  if (event.target.open) {
    // 上次加载失败过就换新定义：折叠再展开等于一次重试，不用非得点按钮。
    answers.recoverOnExpand(id)
    opened.add(id)
  }
}
// 只展示出现次数最多的前 16 个标签，避免筛选条撑成两屏。
const tags = computed(() => tagFacet.value.slice(0, 16))
const crumbs = resourceCrumbs('/faq')

usePageMeta(() => ({
  title: '问答',
  description: '这个站的常见问题与回答，也会作为站内 AI 问答的语料。',
  image: '/api/art/cover.png?seed=site-faq&kind=site',
  url: '/faq'
}))

async function load() {
  loading.value = true
  opened.clear()
  try {
    const data = await api.get('/faq', {
      tag: activeTag.value || undefined,
      page: page.value,
      pageSize: PAGE_SIZE
    })
    items.value = data.items || []
    total.value = data.total || 0
    tagFacet.value = data.tags || []
    // 切标签或删改后当前页可能空掉：回退一页，别停在空白页。
    if (!items.value.length && page.value > 1 && total.value > 0) {
      changePage(page.value - 1)
    }
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
}

// 切标签回第 1 页：否则第 3 页 + 只有 1 页的标签会直接空屏。
function setTag(name) {
  const query = { ...route.query }
  delete query.page
  if (!name) delete query.tag
  else query.tag = name
  router.replace({ query })
}

function changePage(p) {
  const query = { ...route.query }
  if (p > 1) query.page = String(p)
  else delete query.page
  router.replace({ query })
  window.scrollTo({ top: 0, behavior: 'smooth' })
}

watch(() => [activeTag.value, page.value], load)
onMounted(async () => {
  await load()
  openFromHash()
})

// 站外/AI 引用可能带 #faq-<id> 直达某一问：答案默认收起且按需挂载渲染器，
// 浏览器只会滚过去看到一条没展开的标题。这里主动展开目标条目再滚到位。
async function openFromHash() {
  const id = Number(String(window.location.hash || '').replace(/^#faq-/, 0))
  if (!id || !items.value.some((item) => item.id === id)) return
  opened.add(id)
  await nextTick()
  const el = document.getElementById(faqAnchor(id))
  if (!el) return
  el.open = true
  el.scrollIntoView({ block: 'center', behavior: 'smooth' })
}
</script>

<template>
  <div class="page list-page resources-page">
    <header class="page-hero container">
      <PageBreadcrumb :items="crumbs" />
      <span class="eyebrow">问答</span>
      <div class="page-hero-row">
        <div>
          <h1>问答</h1>
          <p class="page-lede">这个站的常见问题与回答，也会作为站内 AI 问答的语料。</p>
        </div>
        <span class="page-count">{{ total }} 问</span>
      </div>
      <!-- 没有就带一句「没找到？直接问 AI」：这里是常见问题，读者的问题常不在此列。 -->
      <div class="faq-ask-bar">
        <span>这里没有你想问的？</span>
        <RouterLink :to="auth.user ? '/ask' : { path: '/login', query: { redirect: '/ask' } }" class="btn btn-ghost btn-sm">
          <Icon name="spark" :size="14" />
          {{ auth.user ? '直接问 AI' : '登录后问 AI' }}
        </RouterLink>
      </div>
    </header>

    <div class="container">
      <div v-if="tags.length" class="filter-tags faq-tags">
        <button type="button" class="tag" :class="{ 'tag--active': !activeTag }" @click="setTag('')">全部</button>
        <button
          v-for="tag in tags"
          :key="tag.name"
          type="button"
          class="tag"
          :class="{ 'tag--active': activeTag === tag.name }"
          @click="setTag(tag.name)"
        >
          {{ tag.name }}<span class="tag-count">{{ tag.count }}</span>
        </button>
      </div>

      <div v-if="loading" class="resources-loading">正在加载…</div>
      <EmptyState v-else-if="!items.length" icon="info" title="还没有问答" description="把高频问题整理进来，读者和 AI 都能用上。" />
      <div v-else class="faq-list">
        <details v-for="item in items" :id="faqAnchor(item.id)" :key="item.id" class="faq-item" @toggle="onToggle(item.id, $event)">
          <summary class="faq-question">
            <Icon name="chevronRight" :size="16" class="faq-caret" />
            <span>{{ item.title }}</span>
          </summary>
          <div class="faq-answer">
            <component :is="answers.get(item.id)" v-if="opened.has(item.id)" :source="item.content" />
          </div>
        </details>
      </div>
      <Pagination v-if="!loading" :page="page" :total="total" :page-size="PAGE_SIZE" @change="changePage" />
    </div>
  </div>
</template>
