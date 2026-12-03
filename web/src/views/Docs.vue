<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../api/client'
import { auth } from '../stores/auth'
import { toastError } from '../stores/toast'
import { buildTree } from '../utils/tree'
import DocTree from '../components/DocTree.vue'
import DocCard from '../components/DocCard.vue'
import DocCardSkeleton from '../components/DocCardSkeleton.vue'
import EmptyState from '../components/EmptyState.vue'
import Icon from '../components/Icon.vue'
import { usePageMeta } from '../composables/usePageMeta'
import '../styles/pages/docs.css'
import '../styles/pages/site-misc.css'

const tree = ref([])
const docs = ref([])
const loading = ref(true)
const loadingMore = ref(false)
const total = ref(0)
const page = ref(1)
const pageSize = 12
const staff = computed(() => ['super_admin', 'admin'].includes(auth.user?.role))
const hasMore = computed(() => docs.value.length < total.value)

usePageMeta(() => ({
  title: '知识库',
  description: '按主题整理的长期笔记：手册、速查、清单。',
  image: '/api/art/cover.png?seed=docs&kind=site',
  url: '/docs'
}))

onMounted(async () => {
  try {
    const [treeData, docData] = await Promise.all([
      api.get('/doc-tree'),
      api.get('/docs', { kind: 'doc', sort: 'popular', pageSize })
    ])
    tree.value = buildTree(treeData.items)
    docs.value = docData.items
    total.value = docData.total || 0
    page.value = 1
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
})

async function loadMore() {
  if (loadingMore.value || !hasMore.value) return
  loadingMore.value = true
  try {
    const data = await api.get('/docs', { kind: 'doc', sort: 'popular', page: page.value + 1, pageSize })
    // 翻页期间新文档会把旧页整体后移，追加时按 id 去重防重复渲染。
    const seen = new Set(docs.value.map((doc) => doc.id))
    docs.value = [...docs.value, ...(data.items || []).filter((doc) => !seen.has(doc.id))]
    page.value = Number(data.page) || page.value + 1
    total.value = data.total || 0
  } catch (err) {
    toastError(err)
  } finally {
    loadingMore.value = false
  }
}
</script>

<template>
  <div class="page docs-page">
    <header class="page-hero container">
      <span class="eyebrow">手册 · 速查</span>
      <h1>知识库</h1>
      <p class="page-lede">按主题整理的长期笔记：手册、速查、清单。它们会被反复修订，而不是随时间沉底。</p>
      <div class="hero-actions">
        <RouterLink to="/series" class="btn btn-ghost btn-sm">浏览合集 <Icon name="arrowRight" :size="14" /></RouterLink>
      </div>
    </header>

    <div class="container docs-layout docs-layout--overview">
      <aside class="docs-side">
        <div class="docs-side-head">
          <span>目录</span>
          <Icon name="layers" :size="15" />
        </div>
        <DocTree :nodes="tree" />
        <p v-if="!tree.length && !loading" class="muted docs-side-empty">还没有建立文档目录。</p>
      </aside>

      <div class="docs-content">
        <div v-if="loading" class="doc-grid">
          <DocCardSkeleton v-for="i in 4" :key="i" />
        </div>
        <EmptyState
          v-else-if="!docs.length"
          icon="book"
          title="知识库还是空的"
          description="先创建一篇文档，再用「上级文档」把它组织成树。"
        >
          <RouterLink v-if="staff" to="/write?kind=doc" class="btn btn-primary btn-sm">新建文档</RouterLink>
        </EmptyState>
        <template v-else>
          <div class="section-head section-head--tight">
            <div>
              <span class="eyebrow">常被翻阅</span>
              <h2>全部文档</h2>
            </div>
            <RouterLink v-if="staff" to="/write?kind=doc" class="text-link">新建文档 <Icon name="plus" :size="14" /></RouterLink>
          </div>
          <div class="doc-grid">
            <DocCard v-for="doc in docs" :key="doc.id" :doc="doc" />
          </div>
          <div v-if="hasMore" class="docs-more">
            <button class="btn btn-ghost" type="button" :disabled="loadingMore" @click="loadMore">
              {{ loadingMore ? '加载中…' : '加载更多' }}
              <Icon v-if="!loadingMore" name="chevronDown" :size="15" />
            </button>
          </div>
        </template>
      </div>
    </div>
  </div>
</template>
