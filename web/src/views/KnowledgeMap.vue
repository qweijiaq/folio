<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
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
const svgRef = ref(null)
// 指针拖拽状态：pointerId 归一，触屏/笔/鼠标同一套代码。
let dragState = null
// 位移超过阈值才算「拖动」，否则松开仍按点击处理，避免手指抖一下就打不开节点。
const DRAG_THRESHOLD = 4
// 一次拖动结束后紧跟的 click 要吞掉，不然拖完地图会顺手打开手指下的节点。
let suppressClick = false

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

// ---- 拖拽：Pointer Events ----
// 鼠标 / 触屏 / 手写笔统一走 pointer*，配合 setPointerCapture 让手指滑出 SVG 边界后
// 依然能收到 move/up（旧的 mouse* 实现在触屏上完全不触发，地图等于卡死）。
function onPointerDown(event) {
  // 只处理主按键；触摸与笔的 button 也是 0。
  if (event.button !== undefined && event.button > 0) return
  dragState = {
    id: event.pointerId,
    x: event.clientX,
    y: event.clientY,
    ox: view.value.x,
    oy: view.value.y,
    moved: false
  }
  dragging.value = true
  try {
    event.currentTarget.setPointerCapture(event.pointerId)
  } catch {
    // 某些旧浏览器不支持捕获，退化为普通事件流即可。
  }
}

function onPointerMove(event) {
  if (!dragState || event.pointerId !== dragState.id) return
  const dx = event.clientX - dragState.x
  const dy = event.clientY - dragState.y
  if (!dragState.moved) {
    if (Math.hypot(dx, dy) < DRAG_THRESHOLD) return
    // 方向锁：首段位移以纵向为主就交给浏览器滚页面（touch-action: pan-y 已经放行），
    // 地图不动，否则在地图上竖划会一边滚页面一边把地图推歪。
    if (Math.abs(dy) > Math.abs(dx)) {
      dragState = null
      dragging.value = false
      return
    }
    dragState.moved = true
  }
  view.value.x = dragState.ox + dx
  view.value.y = dragState.oy + dy
}

function onPointerUp(event) {
  if (!dragState || event.pointerId !== dragState.id) return
  // 真的拖动过才吞掉紧随其后的 click，轻点照常打开节点。
  suppressClick = dragState.moved
  if (event.currentTarget?.releasePointerCapture) {
    try {
      event.currentTarget.releasePointerCapture(dragState.id)
    } catch {
      // 捕获可能已被浏览器自动释放。
    }
  }
  dragState = null
  dragging.value = false
  // 拖拽结束点不在节点上时不会有 click 来消费这个标记，定时清掉，
  // 否则之后第一次正常点击会被误吞。
  if (suppressClick) setTimeout(() => { suppressClick = false }, 0)
}

function onNodeClick(node) {
  if (suppressClick) {
    suppressClick = false
    return
  }
  openNode(node)
}

// ---- 滚轮缩放 ----
// 只在指针位于地图内时拦默认（阻止页面跟着一起滚），触摸板的双指捏合会以
// ctrlKey + wheel 形式到达，同样能缩放。双指触摸捏合（PointerEvents 多指手势）
// 留到 P3，当前触屏靠工具条上的 ＋/－ 按钮缩放。
function onWheel(event) {
  event.preventDefault()
  const step = event.deltaY > 0 ? -0.1 : 0.1
  zoom(step)
}

// Vue 的 @wheel 绑定是普通监听，Chrome 对它默认 passive，阻止不了页面跟着滚。
// 地图容器由 v-else 条件渲染（加载完才有），所以用函数 ref 在元素出现/销毁时
// 挂上和摘下 { passive: false } 的 wheel 监听。
function setMapEl(el) {
  if (el === svgRef.value) return
  svgRef.value?.removeEventListener('wheel', onWheel)
  svgRef.value = el
  el?.addEventListener('wheel', onWheel, { passive: false })
}

onMounted(load)

onBeforeUnmount(() => {
  svgRef.value?.removeEventListener('wheel', onWheel)
  svgRef.value = null
})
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
          :ref="setMapEl"
          class="knowledge-map"
          :class="{ 'is-dragging': dragging }"
          :viewBox="`0 0 ${layout.width} ${layout.height}`"
          role="img"
          aria-label="知识地图"
          @pointerdown.prevent="onPointerDown"
          @pointermove="onPointerMove"
          @pointerup="onPointerUp"
          @pointercancel="onPointerUp"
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
              @click="onNodeClick(node)"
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
