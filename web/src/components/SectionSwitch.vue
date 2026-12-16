<script setup>
import { useRoute } from 'vue-router'
import { auth } from '../stores/auth'

defineProps({ search: Boolean, keyword: String })
const route = useRoute()
</script>

<template>
  <nav v-if="!search || auth.user" class="container section-switch" :aria-label="search ? '搜索方式' : '文章浏览'">
    <template v-if="search">
      <RouterLink :to="route.name === 'search' ? route.fullPath : { name: 'search', query: keyword ? { q: keyword } : {} }">搜索结果</RouterLink>
      <RouterLink :to="route.name === 'ask' ? route.fullPath : { name: 'ask', query: keyword ? { q: keyword } : {} }">AI 回答</RouterLink>
    </template>
    <template v-else>
      <RouterLink :to="{ name: 'articles', query: route.name === 'articles' ? route.query : {} }">全部文章</RouterLink>
      <RouterLink :to="{ name: 'series' }">专题合集</RouterLink>
    </template>
  </nav>
</template>

<style scoped>
.section-switch { display: flex; gap: var(--space-5); margin-bottom: var(--space-5); }
.section-switch a { padding-block: var(--space-2); color: var(--ink-soft); }
.section-switch a[aria-current], .section-switch a:hover { color: var(--ink); font-weight: 600; }
</style>
