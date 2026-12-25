<script setup>
import { nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'

const props = defineProps({
  notes: { type: Array, default: () => [] },
  targetSelector: { type: String, default: '.article-body' }
})

const items = ref([])
const root = ref(null)
const phases = reactive(new Map())
const pending = new Map()
const reduced = window.matchMedia('(prefers-reduced-motion: reduce)')
let resizeObserver
let exposure
let raf = 0

// 括号贴着原段落，旁批文字可以单独向下避让。长段落只拉长直段，笔尖不拉伸。
function brace(height) {
  const mid = height / 2
  const bend = Math.min(10, height / 4)
  return `M2 1 Q9 1 9 ${bend}
    L9 ${mid - bend} Q9 ${mid - 1} 18 ${mid}
    Q9.5 ${mid + 1} 9.5 ${mid + bend}
    L9.5 ${height - bend} Q9.5 ${height - 1} 2 ${height - 1}`
}

function finish(id) {
  phases.set(id, 'shown')
}

function stopObserving() {
  exposure?.disconnect()
  for (const timer of pending.values()) clearTimeout(timer)
  pending.clear()
}

// 正文至少四成可见才落笔。最初的 120ms 用于排除快速滚过或异步插图把段落挤出视口。
function reveal(entries) {
  for (const entry of entries) {
    const block = entry.target
    const id = block.dataset.annotated
    const tall = entry.boundingClientRect.height > entry.rootBounds?.height
    if (!entry.isIntersecting || (!tall && entry.intersectionRatio < .4)) {
      clearTimeout(pending.get(block))
      pending.delete(block)
      continue
    }
    if (phases.has(id) || pending.has(block)) continue
    pending.set(block, setTimeout(() => {
      pending.delete(block)
      const rect = block.getBoundingClientRect()
      const visible = Math.min(rect.bottom, window.innerHeight) - Math.max(rect.top, 0)
      if (!block.isConnected || !rect.height || visible <= 0 || (!tall && visible < rect.height * .4)) return
      exposure.unobserve(block)
      phases.set(id, reduced.matches ? 'shown' : 'drawing')
    }, 120))
  }
}

function measure() {
  const el = document.querySelector(props.targetSelector)
  if (!el || !props.notes.length || window.matchMedia('(max-width: 1240px)').matches) {
    stopObserving()
    for (const id of phases.keys()) finish(id)
    items.value = []
    return
  }

  const base = el.getBoundingClientRect()
  const heights = new Map()
  for (const node of root.value?.querySelectorAll('[data-note-id]') || []) {
    heights.set(node.dataset.noteId, node.offsetHeight)
  }
  const next = []
  let prevBottom = -Infinity
  let missingHeight = false
  for (const { id, text } of props.notes) {
    const block = el.querySelector(`[data-annotated="${id}"]`)
    if (!block) continue
    const rect = block.getBoundingClientRect()
    if (!rect.height) continue
    if (reduced.matches || !exposure) finish(id)
    else if (!phases.has(id)) exposure.observe(block)

    const blockTop = rect.top - base.top
    const height = Math.max(20, rect.height)
    const textHeight = heights.get(id) || 0
    if (!heights.has(id)) missingHeight = true
    const offset = Math.max(0, (Math.min(height, 180) - textHeight) / 2)
    const top = Math.max(blockTop + offset, prevBottom + 16)
    prevBottom = top + textHeight
    next.push({ id, text, top, braceTop: blockTop - top, height, path: brace(height) })
  }
  items.value = next
  if (missingHeight) nextTick(schedule)
}

function schedule() {
  if (raf) return
  raf = window.requestAnimationFrame(() => {
    raf = 0
    measure()
  })
}

onMounted(() => {
  if (typeof IntersectionObserver === 'function') {
    exposure = new IntersectionObserver(reveal, { threshold: [0, .4] })
  }
  const el = document.querySelector(props.targetSelector)
  if (el && typeof ResizeObserver === 'function') {
    resizeObserver = new ResizeObserver(schedule)
    resizeObserver.observe(el)
  }
  window.addEventListener('resize', schedule)
  reduced.addEventListener('change', schedule)
  document.fonts?.addEventListener('loadingdone', schedule)
  schedule()
})
watch(() => props.notes, schedule, { deep: true, flush: 'post' })

onBeforeUnmount(() => {
  window.removeEventListener('resize', schedule)
  reduced.removeEventListener('change', schedule)
  document.fonts?.removeEventListener('loadingdone', schedule)
  if (raf) window.cancelAnimationFrame(raf)
  resizeObserver?.disconnect()
  stopObserving()
})
</script>

<template>
  <aside v-if="items.length" ref="root" class="article-annotations" aria-label="作者批注">
    <div v-for="item in items" :key="item.id" class="annotation"
      :data-note-id="item.id" :data-phase="phases.get(item.id) || 'waiting'"
      :style="{ top: item.top + 'px' }">
      <svg class="annotation-brace" aria-hidden="true" width="20" :height="item.height"
        :style="{ top: item.braceTop + 'px' }">
        <path :d="item.path" pathLength="1" stroke="currentColor" fill="none"
          stroke-width="1.2" stroke-linecap="round" stroke-linejoin="round" />
      </svg>
      <p class="annotation-text" @animationend.self="finish(item.id)">{{ item.text }}</p>
    </div>
  </aside>
</template>
