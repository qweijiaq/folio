<script setup>
import { computed, onMounted, ref } from 'vue'
import { usePageMeta } from '../composables/usePageMeta'
import { site } from '../stores/site'
import '../styles/pages/showcase-tools.css'

// 构建地图：把 npm run build 产出的 build-metrics.json 画成按 gzip 面积的方块图，
// 让「按路由拆包」这件事看得见。不引图表库，用 CSS grid 按比例排布；数据缺失时降级。
usePageMeta(() => ({ title: '构建地图', description: '各路由 chunk 的体积分布，构建时实测。', noindex: true }))

const data = ref(null)
const error = ref('')
const filter = ref('all')

onMounted(async () => {
  try {
    const res = await fetch('/build-metrics.json', { cache: 'no-store' })
    if (!res.ok) throw new Error('missing')
    data.value = await res.json()
  } catch {
    error.value = '没有找到构建数据。先在本机跑一次 npm run build，再打开这个页面。'
  }
})

const MAX_ITEMS = 24

const chunks = computed(() => {
  const list = (data.value?.routeChunks || []).filter((chunk) => chunk.gzipKB > 0)
  return list.slice(0, MAX_ITEMS)
})

const maxGzip = computed(() => chunks.value.reduce((max, chunk) => Math.max(max, chunk.gzipKB), 1))

// 方块跨度按 gzip 面积分档：6 档让最大的块一眼可见，又不至于把小块挤没。
function spanOf(chunk) {
  const ratio = chunk.gzipKB / maxGzip.value
  if (ratio > 0.6) return { col: 4, row: 2 }
  if (ratio > 0.35) return { col: 3, row: 2 }
  if (ratio > 0.2) return { col: 2, row: 2 }
  if (ratio > 0.1) return { col: 2, row: 1 }
  return { col: 1, row: 1 }
}

function githubURL(chunk) {
  const base = (site.owner?.github || '').replace(/\/$/, '')
  if (!base) return ''
  const dir = chunk.name.endsWith('.css') ? 'web/src/styles' : 'web/src'
  return `${base}/tree/main/${dir}`
}

function labelOf(chunk) {
  return chunk.name.replace(/-[A-Za-z0-9_-]{8}\.(js|css)$/, '.$1')
}

const summary = computed(() => [
  { key: 'js', label: '总 JS', value: `${data.value?.jsKB ?? '—'}KB`, note: '未压缩，全部 chunk' },
  { key: 'css', label: '总 CSS', value: `${data.value?.cssKB ?? '—'}KB`, note: '未压缩' },
  { key: 'chunks', label: 'chunk 数', value: data.value ? String(data.value.routeChunks?.length ?? 0) : '—', note: '含路由与共享组件' }
])
</script>

<template>
  <div class="page build-map-page">
    <header class="page-hero container">
      <p class="eyebrow">工程能力 · 构建产物</p>
      <h1>构建地图</h1>
      <p class="page-lede">
        每个方块是一个构建产物，面积按 gzip 体积。按路由拆包后，首屏只加载入口那几块；
        这里能直接看到体积花在哪。
      </p>
    </header>

    <div class="container">
    <p v-if="error" class="muted">{{ error }}</p>

    <template v-else-if="data">
      <dl class="build-map-summary">
        <div v-for="item in summary" :key="item.key">
          <dt>{{ item.label }}</dt>
          <dd>{{ item.value }}</dd>
          <p>{{ item.note }}</p>
        </div>
      </dl>

      <p class="build-map-foot">
        生成于 {{ data.generatedAt?.slice(0, 10) }} · 首访 gzip 约 {{ data.firstVisitKB }}KB（{{ data.firstVisitChunks?.length || 0 }} 个文件）。
        <span v-if="data.routeChunks?.length > MAX_ITEMS">只展示最大的 {{ MAX_ITEMS }} 块。</span>
      </p>

      <div class="build-map-treemap" role="list" aria-label="构建产物体积方块图">
        <component
          :is="githubURL(chunk) ? 'a' : 'div'"
          v-for="chunk in chunks"
          :key="chunk.name"
          role="listitem"
          class="build-map-block"
          :style="{ gridColumn: `span ${spanOf(chunk).col}`, gridRow: `span ${spanOf(chunk).row}` }"
          :href="githubURL(chunk) || undefined"
          :target="githubURL(chunk) ? '_blank' : undefined"
          :rel="githubURL(chunk) ? 'noopener' : undefined"
          :title="`${chunk.name}\nraw ${chunk.rawKB}KB · gzip ${chunk.gzipKB}KB · ${chunk.route}`"
        >
          <span class="build-map-block-name">{{ labelOf(chunk) }}</span>
          <span class="build-map-block-size">{{ chunk.gzipKB }}KB</span>
          <span class="build-map-block-route">{{ chunk.route }}</span>
        </component>
      </div>

      <p class="muted build-map-hint">点击方块在 GitHub 打开对应源码目录（未配置 GitHub 时不跳转）。</p>
    </template>

    <p v-else class="muted loading-line">正在读取构建数据…</p>
    </div>
  </div>
</template>
