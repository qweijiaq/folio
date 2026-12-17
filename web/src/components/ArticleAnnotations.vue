<script setup>
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'

// 作者页边批注：正文块上带 data-annotated="note-N" 标记，批注文字从 note-N 取。
// 组件量出每块相对正文列的位置，在右侧批注栏画一条「大括号」括住该块，旁边放红字。
//
// 为什么用测量 + 绝对定位，而不是把批注直接塞进正文流里：
//   1. 正文行宽要稳定，批注不能撑宽正文；
//   2. 大括号要跟着被注段落的高度一起伸缩（段落多行时括号更高）；
//   3. 窗口/字号变化后能整体重算，不残留错位。

const props = defineProps({
  // [{ id: 'note-1', text: '…' }]，来自 renderMarkdown 的 annotations
  notes: { type: Array, default: () => [] },
  // 被量坐标的容器：用 .article-body（与批注列同一起点的 grid 单元格）。
  // 块本身仍在 .prose 内，querySelector 能命中；基准取 article-body 顶部，
  // 这样 ReadingTools/工具条占的高度会自然计入偏移，括号才能对准段落。
  targetSelector: { type: String, default: '.article-body' }
})

const items = ref([])
const root = ref(null)
let observer = null
let raf = 0

// resolveTarget 根据批注 ID 查找对应的正文块。
function resolveTarget() {
  return document.querySelector(props.targetSelector)
}

// 量一次：对每个 note，找到带 data-annotated 的块，取其顶部偏移，并防止相邻批注彼此重叠。
function measure() {
  const el = resolveTarget()
  if (window.matchMedia('(max-width: 1240px)').matches || !el || !props.notes.length) {
    items.value = []
    return
  }
  const base = el.getBoundingClientRect()
  const renderedHeights = new Map()
  if (root.value) {
    for (const node of root.value.querySelectorAll('.annotation[data-note-id]')) {
      renderedHeights.set(node.getAttribute('data-note-id'), node.getBoundingClientRect().height)
    }
  }
  const next = []
  let prevBottom = -Infinity
  let hasMissingHeight = false
  for (const note of props.notes) {
    const block = el.querySelector(`[data-annotated="${note.id}"]`)
    if (!block) continue
    const idealTop = block.getBoundingClientRect().top - base.top
    const top = Math.max(idealTop, prevBottom + 16)
    const measured = renderedHeights.get(note.id)
    if (!measured) hasMissingHeight = true
    const height = measured || Math.max(48, Math.ceil(note.text.length / 14) * 21 + 26)
    prevBottom = top + height
    next.push({
      id: note.id,
      text: note.text,
      top
    })
  }
  items.value = next
  if (hasMissingHeight && next.length > 1) {
    nextTick(schedule)
  }
}

// schedule 合并短时间内的多次批注位置重算。
function schedule() {
  if (raf) return
  raf = window.requestAnimationFrame(() => {
    raf = 0
    measure()
  })
}

onMounted(() => {
  nextTick(schedule)
  // 字体加载完会改变行高，重新量一次。
  document.fonts?.ready?.then(schedule).catch(() => {})
  window.addEventListener('resize', schedule)
  // 正文在视口内滚动不影响相对位置，但图片懒加载会改高度，用 ResizeObserver 兜住。
  const el = resolveTarget()
  if (el && typeof ResizeObserver === 'function') {
    observer = new ResizeObserver(schedule)
    observer.observe(el)
  }
})

watch(
  () => props.notes,
  () => nextTick(schedule),
  { deep: true }
)

onBeforeUnmount(() => {
  window.removeEventListener('resize', schedule)
  if (raf) window.cancelAnimationFrame(raf)
  observer?.disconnect()
})
</script>

<template>
  <aside v-if="items.length" ref="root" class="article-annotations" aria-label="作者批注">
    <div
      v-for="(item, idx) in items"
      :key="item.id"
      :data-note-id="item.id"
      class="annotation"
      :style="{ top: `${item.top}px` }"
    >
      <span class="annotation-index" aria-hidden="true">{{ String(idx + 1).padStart(2, '0') }}</span>
      <p class="annotation-text">{{ item.text }}</p>
    </div>
  </aside>
</template>
