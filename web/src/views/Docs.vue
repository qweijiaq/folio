<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { auth } from '../stores/auth'
import { pageData } from '../router/pageData'
import { usePageMeta } from '../composables/usePageMeta'
import EmptyState from '../components/EmptyState.vue'

const route = useRoute()
const router = useRouter()
const staff = computed(() => ['super_admin', 'admin'].includes(auth.user?.role))
const failed = ref(false)
const ready = ref(false)
usePageMeta(() => ({ title: '知识库', description: '按主题整理的长期笔记', url: '/docs' }))

// 非空目录已由路由守卫打开具体文档。这里区分空目录与加载失败。
onMounted(async () => {
  try {
    await pageData(route)
  } catch {
    failed.value = true
  } finally {
    ready.value = true
  }
})
</script>

<template>
  <div class="page docs-page">
    <div v-if="ready" class="container page-loading">
      <EmptyState v-if="failed" icon="info" title="暂时无法加载目录">
        <button type="button" class="btn btn-ghost" @click="router.go(0)">重新加载目录</button>
      </EmptyState>
      <EmptyState v-else icon="book" title="知识库还是空的" :description="staff ? '写下第一篇文档，之后可以用上级文档组织目录。' : '暂时没有可以阅读的文档。'">
        <RouterLink v-if="staff" to="/write?kind=doc" class="btn btn-primary btn-sm">新建文档</RouterLink>
      </EmptyState>
    </div>
  </div>
</template>
