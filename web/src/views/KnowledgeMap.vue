<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api/client'
import { toastError } from '../stores/toast'
import { usePageMeta } from '../composables/usePageMeta'
import { buildEdges, layoutMap } from '../utils/mapLayout'
import { resourceCrumbs } from '../data/siteMenu'
import EmptyState from '../components/EmptyState.vue'
import PageBreadcrumb from '../components/PageBreadcrumb.vue'
import '../styles/pages/static-pages.css'

// 手绘知识地图：文章/文档是地点，共享标签的连成小路。纯 SVG + 手绘描边，
// 不引入 d3/vis。可拖拽平移、滚轮缩放；节点点击进详情。
const router = useRouter()
const crumbs = resourceCrumbs('/knowledge-map')
const loading = ref(true)
const rawNodes = ref([])
const view = ref({ x: 0, y: 0, scale: 1 })
const dragging = ref(false)
let dragStart = null

// 每种 kind 各取最近 50 篇（接口 pageSize 上限 50），合计 100 节点，
// 与 utils/mapLayout 的 MAP_LIMIT 一致。地图只画最近的一批，不是全站目录。
const PER_KIND = 50

usePageMeta(() => ({
  title: '知识地图',
  description: '文章与文档是地图上的地点，共享标签的连成小路。展示最近 100 篇，拖拽平移、滚轮缩放。',
  image: '/api/art/cover.png?seed=site-knowledge-map&kind=site',
  url: '/knowledge-map'
}))

const layout = computed(() => layoutMap(rawNodes.value))
const edges = computed(() => buildEdges(layout.value.nodes))
const nodeById = computed(() => {
  const map = new Map()
  for (const n of layout.value.nodes) map.set(n.id, n)
  return map
})

const edgeLines = computed(() =>
  edges.value
    .map((e) => {
      const a = nodeById.value.get(e.from)
      const b = nodeById.value.get(e.to)
      return a && b ? { a, b, key: `${e.from}-${e.to}` } : null
    })
    .filter(Boolean)
)

async function load() {
  loading.value = true
  try {
    // 地图节点上限 100（与 mapLayout 的 MAP_LIMIT 对齐）：文章 + 文档各取最近 50 篇，
    // 接口 pageSize 上限就是 50。超出部分不画，页面文案明说「完整目录见 /docs」，
    // 避免节点被悄悄裁掉却没有任何说明。
    const [articles, docs] = await Promise.all([
      api.get('/docs', { kind: 'article', pageSize: PER_KIND }),
      api.get('/docs', { kind: 'doc', pageSize: PER_KIND })
    ])
    rawNodes.value = [...(articles.items || []), ...(docs.items || [])].map((d) => ({
      id: d.id,
      title: d.title,
      kind: d.kind,
      createdAt: d.publishedAt || d.createdAt,
      tags: d.tags || []
    }))
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
}

function openNode(node) {
  const section = node.kind === 'doc' ? 'docs' : 'articles'
  router.push(`/${section}/${node.id}`)
}

function zoom(delta) {
  view.value.scale = Math.min(2, Math.max(0.5, view.value.scale + delta))
}

function startDrag(event) {
  dragging.value = true
  dragStart = { x: event.clientX, y: event.clientY, ox: view.value.x, oy: view.value.y }
}

function onDrag(event) {
  if (!dragging.value || !dragStart) return
  view.value.x = dragStart.ox + (event.clientX - dragStart.x)
  view.value.y = dragStart.oy + (event.clientY - dragStart.y)
}

function endDrag() {
  dragging.value = false
  dragStart = null
}

onMounted(load)
</script>

<template>
  <div class="page list-page static-page">
    <header class="page-hero container">
      <PageBreadcrumb :items="crumbs" />
      <span class="eyebrow">探索</span>
      <div class="page-hero-row">
        <div>
          <h1>知识地图</h1>
          <p class="page-lede">文章与文档是地图上的地点，共享标签的连成小路。拖拽平移、滚轮缩放。</p>
          <p class="hint map-hint">地图只画最近 100 篇（文章与文档各 50 篇），完整目录见 <RouterLink to="/docs">文档库</RouterLink>。</p>
        </div>
      </div>
    </header>

    <div class="container">
      <div v-if="loading" class="resources-loading">正在绘制…</div>
      <EmptyState v-else-if="!layout.nodes.length" icon="layers" title="地图还是空的" description="写文章或建文档后，它们会出现在地图上。" />
      <div v-else class="map-frame">
        <div class="map-tools">
          <button type="button" class="btn btn-sm" aria-label="放大" @click="zoom(0.2)">＋</button>
          <button type="button" class="btn btn-sm" aria-label="缩小" @click="zoom(-0.2)">－</button>
        </div>
        <svg
          class="knowledge-map"
          :viewBox="`0 0 ${layout.width} ${layout.height}`"
          role="img"
          aria-label="知识地图"
          @mousedown.prevent="startDrag"
          @mousemove="onDrag"
          @mouseup="endDrag"
          @mouseleave="endDrag"
        >
          <g :transform="`translate(${view.x} ${view.y}) scale(${view.scale})`">
            <line
              v-for="line in edgeLines"
              :key="line.key"
              :x1="line.a.x"
              :y1="line.a.y"
              :x2="line.b.x"
              :y2="line.b.y"
              class="map-edge"
            />
            <g
              v-for="node in layout.nodes"
              :key="node.id"
              class="map-node"
              :transform="`translate(${node.x} ${node.y})`"
              role="button"
              tabindex="0"
              :aria-label="node.title"
              @click="openNode(node)"
              @keydown.enter="openNode(node)"
              @keydown.space.prevent="openNode(node)"
            >
              <circle :r="node.r" :class="node.kind === 'doc' ? 'map-node-doc' : 'map-node-article'" />
              <text :y="-node.r - 6" text-anchor="middle" class="map-node-label">{{ node.title }}</text>
            </g>
          </g>
        </svg>
      </div>
    </div>
  </div>
</template>
