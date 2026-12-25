<script setup>
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import EmptyState from '../components/EmptyState.vue'
import SearchField from '../components/SearchField.vue'
import { usePageMeta } from '../composables/usePageMeta'

usePageMeta(() => ({ title: '页面未找到', description: '页面不存在', noindex: true }))

const router = useRouter()
const q = ref('')

// 死路上最需要的是「继续走」：直接搜比让访客退回首页再找搜索框少两步。
// 空关键词也放行（跳 /search 看空态），避免按了回车却毫无反馈。
function submit() {
  const keyword = q.value.trim()
  router.push(keyword ? { path: '/search', query: { q: keyword } } : { path: '/search' })
}
</script>

<template>
  <div class="page notfound-page container">
    <EmptyState icon="info" title="这一页不存在" description="链接可能已经失效，或者内容被移到了别处。可以搜一下，或者回首页。">
      <SearchField v-model="q" @submit="submit" />
      <div class="hero-actions">
        <RouterLink to="/" class="btn btn-ghost btn-sm">回到首页</RouterLink>
        <RouterLink to="/#projects" class="btn btn-ghost btn-sm">项目</RouterLink>
      </div>
    </EmptyState>
  </div>
</template>
