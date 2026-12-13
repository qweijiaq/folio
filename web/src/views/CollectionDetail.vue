<script setup>
import { onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { api } from '../api/client'
import { confirmDialog } from '../stores/confirm'
import { auth } from '../stores/auth'
import { toast, toastError } from '../stores/toast'
import { usePageMeta } from '../composables/usePageMeta'
import EmptyState from '../components/EmptyState.vue'
import Icon from '../components/Icon.vue'
import '../styles/pages/collections.css'

// 策展详情：按 kind 渲染不同卡片（文章/文档/媒体）。条目跳转到对应地址。
const route = useRoute()
const loading = ref(true)
const collection = ref(null)
const failed = ref(false)

const staff = () => ['super_admin', 'admin'].includes(auth.user?.role)

async function load() {
  loading.value = true
  failed.value = false
  try {
    const data = await api.get(`/collections/${route.params.id}`)
    collection.value = data.collection
  } catch (err) {
    failed.value = true
    if (err?.status !== 404) toastError(err)
  } finally {
    loading.value = false
  }
}

async function remove() {
  if (!collection.value) return
  const id = collection.value.id
  const confirmed = await confirmDialog({
    title: '删除合集', message: '确认删除「' + collection.value.title + '」？',
    confirmText: '删除', danger: true
  })
  if (!confirmed || collection.value?.id !== id) return
  try {
    await api.del(`/collections/${collection.value.id}`)
    toast('已删除')
    collection.value = null
    failed.value = true
  } catch (err) {
    toastError(err)
  }
}

const canEdit = () => auth.user && collection.value && (collection.value.ownerID === auth.user.id || staff())

usePageMeta(() => {
  // 合集不存在/不可见：不给自指 canonical，也不让收录。
  if (failed.value) {
    return { title: '合集不存在', description: '它可能已删除或不可见。', noindex: true }
  }
  return {
    title: collection.value?.title || '策展',
    description: collection.value?.description || '按主题策展的合集。',
    url: collection.value ? `/collections/${collection.value.id}` : '/collections'
  }
})

watch(() => route.params.id, load)
onMounted(load)
</script>

<template>
  <div class="page list-page collections-page">
    <div class="container">
      <div v-if="loading" class="resources-loading">正在加载…</div>
      <EmptyState v-else-if="failed || !collection" icon="layers" title="合集不存在" description="它可能已删除或不可见。">
        <RouterLink to="/collections" class="btn btn-sm">返回策展</RouterLink>
      </EmptyState>
      <template v-else>
        <header class="collection-head">
          <RouterLink to="/collections" class="collection-back">
            <Icon name="arrowLeft" :size="14" /> 全部策展
          </RouterLink>
          <h1>{{ collection.title }}
            <span v-if="collection.official" class="collection-official">官方</span>
          </h1>
          <p v-if="collection.description" class="collection-desc">{{ collection.description }}</p>
          <div class="collection-meta">
            <span>{{ collection.owner?.nickname || collection.owner?.username }}</span>
            <span>{{ collection.items?.length || 0 }} 项</span>
            <button v-if="canEdit()" type="button" class="text-link" @click="remove">删除合集</button>
          </div>
        </header>

        <EmptyState v-if="!collection.items?.length" icon="layers" title="合集还是空的" description="添加文章或媒体后再来。" />
        <ol v-else class="collection-items">
          <li v-for="(item, i) in collection.items" :key="`${item.kind}-${item.id}`" class="collection-item">
            <span class="collection-index">{{ String(i + 1).padStart(2, '0') }}</span>
            <RouterLink :to="item.url" class="collection-item-body">
              <span class="collection-item-kind">{{ item.kind === 'media' ? '媒体' : item.kind === 'doc' ? '文档' : '文章' }}</span>
              <span class="collection-item-title">{{ item.title }}</span>
              <span v-if="item.note" class="collection-item-note">{{ item.note }}</span>
            </RouterLink>
          </li>
        </ol>
      </template>
    </div>
  </div>
</template>
