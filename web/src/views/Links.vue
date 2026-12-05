<script setup>
import { computed, ref } from 'vue'
import { usePageMeta } from '../composables/usePageMeta'
import { CHECKED_AT, linkGroups } from '../data/linkGroups'
import { resourceCrumbs } from '../data/siteMenu'
import Icon from '../components/Icon.vue'
import EmptyState from '../components/EmptyState.vue'
import PageBreadcrumb from '../components/PageBreadcrumb.vue'
import '../styles/pages/static-pages.css'

// 外部导航：分类卡片 + 本地搜索过滤。外链统一 noopener noreferrer。
const query = ref('')
// 面包屑与头部「资源」高亮同一份清单反查，改 siteMenu 一处全站跟上。
const crumbs = resourceCrumbs('/links')

usePageMeta(() => ({
  title: '链接导航',
  description: '友链、常用工具与学习资源，可直接跳转。',
  image: '/api/art/cover.png?seed=site-links&kind=site',
  url: '/links'
}))

const filtered = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return linkGroups
  return linkGroups
    .map((group) => ({
      ...group,
      links: group.links.filter(
        (l) => l.title.toLowerCase().includes(q) || l.desc.toLowerCase().includes(q)
      )
    }))
    .filter((group) => group.links.length)
})
</script>

<template>
  <div class="page list-page static-page">
    <header class="page-hero container">
      <PageBreadcrumb :items="crumbs" />
      <span class="eyebrow">导航</span>
      <div class="page-hero-row">
        <div>
          <h1>导航</h1>
          <p class="page-lede">友链、常用工具与学习资源。核验时间 {{ CHECKED_AT }}。</p>
        </div>
      </div>
    </header>

    <div class="container">
      <label class="links-search">
        <Icon name="search" :size="16" />
        <input v-model="query" type="search" placeholder="搜索标题或描述…" aria-label="搜索导航" />
      </label>

      <EmptyState
        v-if="!filtered.length"
        icon="search"
        title="没有匹配的链接"
        description="换个关键词试试，或清空搜索框看全部导航。"
      />
      <section v-for="group in filtered" :key="group.name" class="link-group">
        <h2 class="link-group-title"><Icon :name="group.icon" :size="18" /> {{ group.name }}</h2>
        <div class="link-grid">
          <a
            v-for="link in group.links"
            :key="link.url"
            :href="link.url"
            class="link-card"
            target="_blank"
            rel="noopener noreferrer"
          >
            <span class="link-card-title">{{ link.title }} <Icon name="arrowRight" :size="13" /></span>
            <span class="link-card-desc">{{ link.desc }}</span>
          </a>
        </div>
      </section>
    </div>
  </div>
</template>
