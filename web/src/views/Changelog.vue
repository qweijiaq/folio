<script setup>
import { computed, ref } from 'vue'
import { usePageMeta } from '../composables/usePageMeta'
import { changelog } from '../data/changelog'
import { resourceCrumbs } from '../data/siteMenu'
import PageBreadcrumb from '../components/PageBreadcrumb.vue'
import '../styles/pages/static-pages.css'

// 变更日志：时间轴布局 + tag 筛选。数据来自真实 Git 提交，不编造版本。
const tagFilter = ref('')
const crumbs = resourceCrumbs('/changelog')
const tags = [
  { key: '', label: '全部' },
  { key: 'feature', label: '新功能' },
  { key: 'fix', label: '修复' },
  { key: 'perf', label: '性能' },
  { key: 'design', label: '设计' }
]

usePageMeta(() => ({
  title: '变更日志',
  description: '站点功能更新记录，按版本与日期归档。',
  image: '/api/art/cover.png?seed=site-changelog&kind=site',
  url: '/changelog'
}))

const entries = computed(() => {
  if (!tagFilter.value) return changelog
  return changelog
    .map((e) => ({ ...e, items: e.items.filter((it) => it.tag === tagFilter.value) }))
    .filter((e) => e.items.length)
})

function tagLabel(tag) {
  return tags.find((t) => t.key === tag)?.label || tag
}
</script>

<template>
  <div class="page list-page static-page">
    <header class="page-hero container">
      <PageBreadcrumb :items="crumbs" />
      <span class="eyebrow">演进</span>
      <div class="page-hero-row">
        <div>
          <h1>变更日志</h1>
          <p class="page-lede">站点功能更新记录，按版本与日期归档。</p>
          <p class="hint">条目按里程碑人工归档，不是自动生成的全部提交；日常改动见代码考古页。</p>
        </div>
      </div>
    </header>

    <div class="container changelog-container">
      <div class="changelog-filter">
        <button
          v-for="t in tags"
          :key="t.key"
          type="button"
          class="media-chip"
          :class="{ 'media-chip--active': tagFilter === t.key }"
          @click="tagFilter = t.key"
        >
          {{ t.label }}
        </button>
      </div>

      <ol class="changelog-timeline">
        <li v-for="entry in entries" :key="entry.version" class="changelog-node">
          <div class="changelog-node-head">
            <span class="changelog-version">v{{ entry.version }}</span>
            <span class="changelog-date">{{ entry.date }}</span>
          </div>
          <h2 class="changelog-title">{{ entry.title }}</h2>
          <ul class="changelog-items">
            <li v-for="(item, i) in entry.items" :key="i">
              <span class="changelog-tag" :data-tag="item.tag">{{ tagLabel(item.tag) }}</span>
              {{ item.text }}
            </li>
          </ul>
        </li>
      </ol>
    </div>
  </div>
</template>
