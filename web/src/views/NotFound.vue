<script setup>
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import EmptyState from '../components/EmptyState.vue'
import LostAnimal from '../components/LostAnimal.vue'
import Icon from '../components/Icon.vue'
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
    <LostAnimal />
    <EmptyState icon="info" title="这一页不存在" description="这页走丢了。要不回首页看看？链接也可能已经失效，或者内容被移到了别处。">
      <!-- 搜索框复用搜索页的 .search-form；宽度由 global.css 的 .notfound-page 规则补足。 -->
      <form class="search-form" @submit.prevent="submit">
        <Icon name="search" :size="20" />
        <input v-model="q" type="search" placeholder="搜索文章、知识库…" aria-label="搜索" />
        <button class="btn btn-primary" type="submit">搜索</button>
      </form>
      <div class="hero-actions">
        <RouterLink to="/" class="btn btn-ghost btn-sm">回到首页</RouterLink>
        <RouterLink to="/projects" class="btn btn-ghost btn-sm">项目</RouterLink>
        <RouterLink to="/about" class="btn btn-ghost btn-sm">关于</RouterLink>
      </div>
    </EmptyState>
  </div>
</template>
