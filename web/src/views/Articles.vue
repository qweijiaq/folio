<script setup>
import SectionHeading from '../components/SectionHeading.vue'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import { auth } from '../stores/auth'
import { toastError } from '../stores/toast'
import { categories, loadCategories, loadTags } from '../stores/taxonomy'
import DocCard from '../components/DocCard.vue'
import DocCardSkeleton from '../components/DocCardSkeleton.vue'
import Pagination from '../components/Pagination.vue'
import SelectBox from '../components/SelectBox.vue'
import EmptyState from '../components/EmptyState.vue'
import Icon from '../components/Icon.vue'
import { usePageMeta } from '../composables/usePageMeta'
import { useGuardedAsync } from '../composables/useRequest'
import { pickRandomDoc } from '../utils/randomDoc'
import BlindReveal from '../components/BlindReveal.vue'
import { toast } from '../stores/toast'
import '../styles/pages/articles.css'
import '../styles/pages/site-misc.css'

const route = useRoute()
const router = useRouter()
const { run: guardedRun } = useGuardedAsync()

const docs = ref([])
const total = ref(0)
// 页码以 URL 为唯一事实源：翻页写 route.query.page，由 watch 统一触发加载。
const page = computed(() => Number(route.query.page) || 1)
const pageSize = 9
const loading = ref(true)
const tags = ref([])
const tagsExpanded = ref(false)
const tagRow = ref(null)
const tagLimit = ref(3)
let observer
onMounted(() => {
  observer = new ResizeObserver(([entry]) => {
    // 为“全部”和折叠按钮预留空间，长标签由 CSS 收口。
    const em = parseFloat(getComputedStyle(tagRow.value).fontSize)
    tagLimit.value = Math.max(1, Math.min(7, Math.floor((entry.contentRect.width / em - 7) / 5)))
  })
  observer.observe(tagRow.value)
})
onBeforeUnmount(() => observer?.disconnect())

const activeTag = computed(() => (route.query.tag ? String(route.query.tag) : ''))
const visibleTags = computed(() => {
  if (tagsExpanded.value || tags.value.length <= tagLimit.value) return tags.value
  const head = tags.value.slice(0, tagLimit.value)
  if (activeTag.value && !head.some((t) => t.name === activeTag.value)) {
    const current = tags.value.find((t) => t.name === activeTag.value)
    if (current) return [...head.slice(0, tagLimit.value - 1), current]
  }
  return head
})
const hiddenTagCount = computed(() => Math.max(0, tags.value.length - visibleTags.value.length))
const hiddenTagNames = computed(() => {
  const shownSet = new Set(visibleTags.value.map((t) => t.name))
  return tags.value.filter((t) => !shownSet.has(t.name)).map((t) => `#${t.name}`).join(' · ')
})
const activeCategory = computed(() => (route.query.category ? String(route.query.category) : ''))
const categoryFilterOptions = computed(() => [
  { value: '', label: '全部分类' },
  ...categories.value.map((category) => ({ value: String(category.id), label: `${category.name} · ${category.count}` }))
])
const activeCategoryName = computed(() => categories.value.find((c) => String(c.id) === activeCategory.value)?.name || '')
const sort = computed(() => (route.query.sort ? String(route.query.sort) : 'latest'))
const keyword = computed(() => (route.query.q ? String(route.query.q) : ''))
const author = computed(() => (route.query.author ? String(route.query.author) : ''))
const staff = computed(() => ['super_admin', 'admin'].includes(auth.user?.role))

usePageMeta(() => ({
  title: '文章',
  description: '较长的思考、读书笔记，以及一些还没想清楚的问题。',
  image: '/api/art/cover.png?seed=articles&kind=site',
  url: '/articles'
}))

async function load() {
  loading.value = true
  const { stale, value, error } = await guardedRun(({ signal }) =>
    api.get(
      '/docs',
      {
        kind: 'article',
        page: page.value,
        pageSize,
        tag: activeTag.value || undefined,
        categoryID: activeCategory.value || undefined,
        sort: sort.value,
        q: keyword.value || undefined,
        author: author.value || undefined
      },
      { signal }
    )
  )
  if (stale) return
  loading.value = false
  if (error) return toastError(error)
  docs.value = value.items
  total.value = value.total
}

async function loadTaxonomy() {
  const [tagItems] = await Promise.all([loadTags(false, 'article'), loadCategories()])
  if (tagItems) tags.value = tagItems
}

function setTag(name) {
  const query = { ...route.query }
  delete query.page
  if (!name) delete query.tag
  else query.tag = name
  router.push({ name: 'articles', query })
}

function setCategory(value) {
  value = String(value || '')
  const query = { ...route.query }
  delete query.page
  if (!value) delete query.category
  else query.category = value
  router.push({ name: 'articles', query })
}

function setSort(value) {
  const query = { ...route.query }
  delete query.page
  if (value === 'latest') delete query.sort
  else query.sort = value
  router.push({ name: 'articles', query })
}

function changePage(p) {
  const query = { ...route.query }
  if (p > 1) query.page = String(p)
  else delete query.page
  router.replace({ query })
  window.scrollTo({ top: 0, behavior: 'smooth' })
}

// 随机漫游：从当前已加载列表里抽一篇，先弹盲盒揭晓，再决定是否进入。
const blindDoc = ref(null)
function wander() {
  const doc = pickRandomDoc(docs.value)
  if (!doc) {
    toast('没有可随机的内容', 'error')
    return
  }
  blindDoc.value = doc
}
function openBlind(doc) {
  blindDoc.value = null
  router.push(`/articles/${doc.id}`)
}
function rerollBlind() {
  blindDoc.value = pickRandomDoc(docs.value)
}

// 筛选/页码统一由 URL 驱动：route.query 变化即重新加载（守卫会取消旧请求）。
watch(() => route.query, load)

onMounted(() => {
  load()
  loadTaxonomy()
})
</script>

<template>
  <div class="page list-page">
    <SectionHeading title="文章" seal="文集">
      <span class="page-count">{{ total }} 篇</span>
      <button
        type="button"
        class="btn btn-ghost btn-sm random-wander"
        :disabled="loading || !docs.length"
        :title="loading || !docs.length ? '还没有可随机的内容' : '随机读一篇'"
        aria-label="随机读一篇"
        @click="wander"
      >
        <Icon name="spark" :size="14" /> 随机读一篇
      </button>
    </SectionHeading>

    <div class="container">
      <div class="filter-bar">
        <div ref="tagRow" class="filter-tags" :class="{ expanded: tagsExpanded }">
          <button class="tag" :aria-pressed="!activeTag" :class="{ 'tag--active': !activeTag }" type="button" @click="setTag('')">全部</button>
          <button
            v-for="tag in visibleTags"
            :key="tag.name"
            class="tag"
            :aria-pressed="activeTag === tag.name"
            :class="{ 'tag--active': activeTag === tag.name }"
            type="button"
            :title="`全部文章中使用「${tag.name}」的数量`"
            @click="setTag(tag.name)"
          >
            <span class="filter-name">{{ tag.name }}</span>
            <span class="tag-count">{{ tag.count }}</span>
          </button>
          <button
            v-if="hiddenTagCount > 0 || tagsExpanded"
            :aria-expanded="tagsExpanded"
            class="tag tag--more"
            type="button"
            :title="tagsExpanded ? '收起标签' : hiddenTagNames"
            @click="tagsExpanded = !tagsExpanded"
          >
            {{ tagsExpanded ? '收起' : '+' + hiddenTagCount }}
          </button>
        </div>
        <div class="filter-right">
          <SelectBox
            class="category-select"
            :model-value="activeCategory"
            :options="categoryFilterOptions"
            aria-label="按分类筛选"
            @update:model-value="setCategory"
          />
          <div class="sort-group" role="group" aria-label="文章排序">
            <button type="button" :aria-pressed="sort === 'latest'" :class="{ active: sort === 'latest' }" @click="setSort('latest')">最新</button>
            <button type="button" :aria-pressed="sort === 'popular'" :class="{ active: sort === 'popular' }" @click="setSort('popular')">最多阅读</button>
            <button type="button" :aria-pressed="sort === 'likes'" :class="{ active: sort === 'likes' }" @click="setSort('likes')">最多点赞</button>
          </div>
        </div>
      </div>

      <div v-if="activeCategory" class="filter-note">
        <Icon name="layers" :size="15" />
        {{ activeCategoryName || '当前分类' }}分类，共 {{ total }} 篇
        <RouterLink :to="{ name: 'articles' }" class="filter-clear">查看全部</RouterLink>
      </div>
      <div v-if="keyword" class="filter-note">
        <Icon name="search" :size="15" />
        包含「{{ keyword }}」的文章，共 {{ total }} 篇
      </div>
      <div v-if="author" class="filter-note">
        <Icon name="user" :size="15" />
        @{{ author }} 的文章，共 {{ total }} 篇
        <RouterLink :to="{ name: 'articles' }" class="filter-clear">查看全部</RouterLink>
      </div>

      <div v-if="loading && !docs.length" class="doc-grid">
        <DocCardSkeleton v-for="i in pageSize" :key="i" />
      </div>
      <EmptyState
        v-else-if="!docs.length"
        icon="edit"
        title="这里还没有文章"
        :description="activeTag ? '这个标签下暂时没有内容，换一个标签看看。' : staff ? '写下第一篇，让书架开始生长。' : '文章会出现在这里。'"
      >
        <RouterLink v-if="staff" to="/write" class="btn btn-primary btn-sm">去写作</RouterLink>
      </EmptyState>
      <div v-else class="doc-grid" :aria-busy="loading">
        <DocCard v-for="doc in docs" :key="doc.id" :doc="doc" />
      </div>

      <Pagination v-if="total" :page="page" :total="total" :page-size="pageSize" @change="changePage" />
    </div>
    <BlindReveal v-if="blindDoc" :doc="blindDoc" :pool-size="docs.length" @open="openBlind" @reroll="rerollBlind" @close="blindDoc = null" />
  </div>
</template>
