<script setup>
// 我的文章 / 我的文档面板（壳层按 tab 传 kind）。
// 加载顺序保持原 loadTab：先 /me/docs，articles 再补拉 /me/settings 取置顶文档 id。
import { onMounted, ref } from 'vue'
import { api } from '../../api/client'
import { refreshMe } from '../../stores/auth'
import { toast, toastError } from '../../stores/toast'
import { confirmDialog } from '../../stores/confirm'
import { invalidate as invalidateTaxonomy } from '../../stores/taxonomy'
import { invalidateDocLinks } from '../../composables/useDocLinks'
import { timeAgo, dateTimeShort } from '../../utils/format'
import { guardBusy } from '../../composables/useRequest'
import EmptyState from '../../components/EmptyState.vue'
import Icon from '../../components/Icon.vue'
import { docHref } from './shared'

const props = defineProps({
  kind: { type: String, default: 'articles' }
})
const emit = defineEmits(['loaded'])

const loading = ref(true)
const myDocs = ref([])
const featuredDocID = ref(null)
const featuring = ref(false)

async function loadDocs() {
  loading.value = true
  try {
    const data = await api.get('/me/docs', {
      kind: props.kind === 'articles' ? 'article' : 'doc',
      pageSize: 50
    })
    myDocs.value = data.items
    if (props.kind === 'articles') {
      const settings = await api.get('/me/settings')
      featuredDocID.value = settings.settings?.featuredDocID || null
    }
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
    emit('loaded')
  }
}

async function toggleFeatured(doc) {
  const next = featuredDocID.value === doc.id ? 0 : doc.id
  await guardBusy(featuring, async () => {
    try {
      await api.put('/me/featured-doc', { docID: next })
      featuredDocID.value = next || null
      toast(next ? '已置顶到公开主页' : '已取消置顶')
    } catch (err) {
      toastError(err)
    }
  })
}

async function removeDoc(doc) {
  if (!(await confirmDialog({ title: '删除内容', message: `删除「${doc.title}」？文档的子文档和所有互动也会一并删除。`, confirmText: '删除', danger: true }))) return
  try {
    await api.del(`/docs/${doc.id}`)
    await loadDocs()
    await refreshMe()
    // 删除文档影响交叉链接与分类/标签计数，失效共享缓存。
    invalidateTaxonomy()
    invalidateDocLinks()
    toast('已删除')
  } catch (err) {
    toastError(err)
  }
}

onMounted(loadDocs)
</script>

<template>
  <div class="panel">
    <header class="panel-head panel-head--row">
      <div>
        <h2>{{ kind === 'articles' ? '我的文章' : '我的文档' }}</h2>
        <p>草稿和定时内容不会出现在公开列表，发布后才会公开。</p>
      </div>
      <RouterLink :to="kind === 'docs' ? '/write?kind=doc' : '/write'" class="btn btn-primary btn-sm">
        <Icon name="plus" :size="15" />
        新建{{ kind === 'articles' ? '文章' : '文档' }}
      </RouterLink>
    </header>

    <p v-if="loading" class="muted loading-line">正在加载…</p>
    <EmptyState
      v-else-if="!myDocs.length"
      icon="edit"
      :title="kind === 'articles' ? '还没有文章' : '还没有文档'"
      description="写下第一篇，它会出现在这里。"
    >
      <RouterLink :to="kind === 'docs' ? '/write?kind=doc' : '/write'" class="btn btn-ghost btn-sm">开始写作</RouterLink>
    </EmptyState>

    <div v-else class="content-list">
      <article v-for="doc in myDocs" :key="doc.id" class="content-row">
        <div class="content-row-main">
          <RouterLink :to="docHref(doc)" class="content-row-title">{{ doc.title }}</RouterLink>
          <div class="content-row-meta">
            <span class="badge" :class="doc.status === 'draft' ? 'badge-draft' : doc.status === 'scheduled' ? 'badge-scheduled' : 'badge-live'">
              {{ doc.status === 'draft' ? '草稿' : doc.status === 'scheduled' ? '定时发布' : '已发布' }}
            </span>
            <time :datetime="doc.updatedAt" :title="dateTimeShort(doc.updatedAt)">{{ timeAgo(doc.updatedAt) }}更新</time>
            <span>{{ doc.viewCount }} 阅读</span>
            <span>{{ doc.likeCount }} 赞</span>
            <span v-if="doc.commentCount">{{ doc.commentCount }} 评论</span>
          </div>
        </div>
        <div class="content-row-actions">
          <button
            v-if="kind === 'articles' && doc.status === 'published'"
            class="btn btn-ghost btn-sm"
            type="button"
            :disabled="featuring"
            :aria-busy="featuring || undefined"
            @click="toggleFeatured(doc)"
          >
            {{ featuredDocID === doc.id ? '取消置顶' : '置顶' }}
          </button>
          <RouterLink :to="`/write/${doc.id}`" class="btn btn-ghost btn-sm">编辑</RouterLink>
          <button class="icon-btn danger" type="button" aria-label="删除" @click="removeDoc(doc)">
            <Icon name="trash" :size="17" />
          </button>
        </div>
      </article>
    </div>
  </div>
</template>
