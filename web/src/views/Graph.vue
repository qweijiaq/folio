<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api/client'
import { usePageMeta } from '../composables/usePageMeta'
import { layoutGraph } from '../utils/graphLayout'
import EmptyState from '../components/EmptyState.vue'
import '../styles/pages/showcase-tools.css'

usePageMeta(() => ({ title: '知识图谱', description: '文章与文档的双向链接关系图。', noindex: true }))

const router = useRouter()
const data = ref(null)
const loading = ref(true)
const hovered = ref(null)
const size = ref({ width: 640, height: 480 })

const WIDTH = 760
const HEIGHT = 560

const nodes = computed(() => data.value?.nodes || [])
const edges = computed(() => data.value?.edges || [])

const layout = computed(() => layoutGraph(nodes.value, { width: WIDTH, height: HEIGHT }))
const byId = computed(() => Object.fromEntries(layout.value.points.map((p) => [p.id, p])))

// 相邻边高亮：hover 一个节点时，与它相连的边加粗，其余淡化。
const activeEdges = computed(() => {
  if (!hovered.value) return null
  return new Set(
    edges.value
      .map((edge, i) => ({ edge, i }))
      .filter(({ edge }) => edge.source === hovered.value || edge.target === hovered.value)
      .map(({ i }) => i)
  )
})

onMounted(async () => {
  try {
    data.value = await api.get('/graph')
  } catch {
    data.value = { nodes: [], edges: [], truncated: false }
  } finally {
    loading.value = false
  }
})

function nodeRadius(node) {
  return node.kind === 'article' ? 7 : 5
}

function labelOf(node) {
  const title = String(node.title || '')
  return title.length > 6 ? `${title.slice(0, 6)}…` : title
}

function go(node) {
  router.push(node.kind === 'doc' ? `/docs/${node.id}` : `/articles/${node.id}`)
}
</script>

<template>
  <div class="page graph-page">
    <header class="page-hero container">
      <span class="eyebrow">知识库 · 关系</span>
      <h1>知识图谱</h1>
      <p class="page-lede">把文章和文档之间的双向链接画出来——同一个想法在哪儿被引用、从哪儿延伸出去。</p>
    </header>

    <div class="container">
      <p v-if="loading" class="muted loading-line">正在整理关系图…</p>
      <EmptyState
        v-else-if="!nodes.length"
        icon="share"
        title="还没有关系图"
        description="还没有带双向链接的公开内容，先在正文里写 [[标题]] 试试。"
      />
      <template v-else>
        <p v-if="data.truncated" class="graph-truncated">仅显示前 200 篇，完整请用搜索。</p>
        <div class="graph-legend">
          <span class="graph-legend-item"><i class="graph-dot graph-dot--article"></i>文章</span>
          <span class="graph-legend-item"><i class="graph-dot graph-dot--doc"></i>文档</span>
          <span class="graph-legend-item muted">共 {{ nodes.length }} 个节点 · {{ edges.length }} 条链接</span>
        </div>

        <div class="graph-scroll">
          <svg
            class="graph-canvas"
            :viewBox="`0 0 ${WIDTH} ${HEIGHT}`"
            role="img"
            :aria-label="`${nodes.length} 个节点、${edges.length} 条链接的知识图谱`"
          >
            <line
              v-for="(edge, i) in edges"
              :key="`e-${i}`"
              :x1="byId[edge.source]?.x"
              :y1="byId[edge.source]?.y"
              :x2="byId[edge.target]?.x"
              :y2="byId[edge.target]?.y"
              class="graph-edge"
              :class="{
                'is-bi': edge.bidirectional,
                'is-active': activeEdges && activeEdges.has(i),
                'is-dim': activeEdges && !activeEdges.has(i)
              }"
            />
            <g
              v-for="node in layout.points"
              :key="`n-${node.id}`"
              class="graph-node"
              tabindex="0"
              role="link"
              :aria-label="`${node.title}，跳转`"
              @mouseenter="hovered = node.id"
              @mouseleave="hovered = null"
              @focus="hovered = node.id"
              @blur="hovered = null"
              @click="go(node)"
              @keydown.enter.prevent="go(node)"
            >
              <circle
                :cx="node.x"
                :cy="node.y"
                :r="nodeRadius(node)"
                class="graph-dot"
                :class="node.kind === 'article' ? 'graph-dot--article' : 'graph-dot--doc'"
              />
              <text :x="node.x" :y="node.y - nodeRadius(node) - 5" class="graph-label" text-anchor="middle">
                {{ labelOf(node) }}
              </text>
            </g>
          </svg>
        </div>
      </template>
    </div>
  </div>
</template>
