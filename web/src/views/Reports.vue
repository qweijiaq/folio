<script setup>
import SectionHeading from '../components/SectionHeading.vue'
import { computed, onMounted, watch } from 'vue'
import { usePagedResources } from '../composables/usePagedResources'
import { useRoute, useRouter } from 'vue-router'
import { usePageMeta } from '../composables/usePageMeta'
import MarkdownView from '../components/MarkdownView.vue'
import EmptyState from '../components/EmptyState.vue'
import Pagination from '../components/Pagination.vue'
import { shortDate } from '../utils/format'
import { prefixedTag } from '../utils/media'

import '../styles/pages/resources.css'

// 月度/年度报告：时间轴布局（仿 Timeline.vue），每份报告一张卡片。
// 报告正文里的统计数字应来自真实 /api/site 聚合，本页只渲染正文 Markdown。
// 分页以 URL 的 page 为唯一事实源；后端按更新序返回（最近整理的在前）。
const PAGE_SIZE = 20

const route = useRoute()
const router = useRouter()

const page = computed(() => Math.max(1, Number(route.query.page) || 1))

usePageMeta(() => ({
  title: '报告',
  description: '以月或年为单位，把站点的成长摊开来讲，数字都来自真实统计。',
  image: '/api/art/cover.png?seed=site-reports&kind=site',
  url: '/reports'
}))

function periodOf(tags) {
  return prefixedTag(tags, 'period')
}

const withPeriod = computed(() =>
  items.value.map((item) => ({
    ...item,
    period: periodOf(item.tags) || (item.publishedAt ? String(item.publishedAt).slice(0, 7) : '')
  }))
)

const { items, total, loading, load } = usePagedResources(
  '/reports', page, PAGE_SIZE, changePage
)

function changePage(p) {
  const query = { ...route.query }
  if (p > 1) query.page = String(p)
  else delete query.page
  router.replace({ query })
  window.scrollTo({ top: 0, behavior: 'smooth' })
}

watch(page, load)
onMounted(load)
</script>

<template>
  <div class="page list-page resources-page">
    <SectionHeading title="报告" seal="纪要" motif="geese">
      <span class="page-count">{{ total }} 份</span>
    </SectionHeading>

    <div class="container" :aria-busy="loading">
      <div v-if="loading && !items.length" class="resources-loading">正在加载…</div>
      <EmptyState v-else-if="!items.length" icon="chart" title="还没有报告" description="攒够几份再上线，别让入口空着。" />
      <ol v-else class="report-timeline">
        <li v-for="item in withPeriod" :key="item.id" class="report-node">
          <span class="report-period">{{ item.period || shortDate(item.publishedAt) }}</span>
          <article class="report-card">
            <h2 class="report-title">{{ item.title }}</h2>
            <p v-if="item.abstract" class="report-abstract">{{ item.abstract }}</p>
            <details class="report-detail">
              <summary>阅读报告</summary>
              <MarkdownView :source="item.content" />
            </details>
          </article>
        </li>
      </ol>
      <Pagination v-if="total" :inert="loading" :page="page" :total="total" :page-size="PAGE_SIZE" @change="changePage" />
    </div>
  </div>
</template>
