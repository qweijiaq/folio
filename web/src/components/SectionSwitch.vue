<script setup>
import { useRoute } from 'vue-router'
import { auth } from '../stores/auth'

defineProps({ search: Boolean, keyword: String })
const route = useRoute()
const browsing = [['articles', '全部文章'], ['series', '专题合集']]
const searching = [['search', '搜索结果'], ['ask', 'AI 回答']]
</script>

<template>
  <header class="container section-switch">
    <h1 v-if="search && !auth.user">搜索</h1>
    <nav v-else :aria-label="search ? '搜索方式' : '文章浏览'">
      <template v-for="[name, label] in (search ? searching : browsing)" :key="name">
        <component :is="route.name === name ? 'h1' : 'span'">
          <RouterLink :to="route.name === name ? route.fullPath : { name, query: search && keyword ? { q: keyword } : {} }">{{ label }}</RouterLink>
        </component>
      </template>
    </nav>
    <slot />
  </header>
</template>

<style scoped>
.section-switch, .section-switch nav { display: flex; gap: var(--space-3); align-items: baseline; }
.section-switch {
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  margin-block: var(--space-2) var(--space-4);
}
.section-switch h1 { font: 520 var(--fs-reader-headline)/1.4 var(--display); }
.section-switch span { color: var(--ink-faint); font-size: var(--fs-text); }
.section-switch a { display: inline-block; padding-block: var(--space-half); color: inherit; }
.section-switch a:hover { color: var(--accent-strong); }
@media (max-width: 640px) {
  .section-switch { gap: var(--space-2); margin-block: 0 var(--space-3); }
}
</style>
