<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ui } from '../stores/ui'
import { computeCoverSize, drawCover } from '../utils/sketch'

const props = defineProps({
  doc: { type: Object, default: null },
  seed: { type: [String, Number], default: '' },
  title: { type: String, default: '' },
  abstract: { type: String, default: '' },
  tags: { type: Array, default: () => [] },
  category: { type: String, default: '' },
  kind: { type: String, default: 'article' },
  alt: { type: String, default: '' },
  // 卡片下方已有同一段文字时传 true：封面只留图案，不再把标题/摘要/标签画第二遍。
  textless: { type: Boolean, default: false }
})

const canvas = ref(null)
let resizeObserver = null
let intersectionObserver = null
let resizeTimer = 0
let visible = false
// 上次画布尺寸签名（`宽x高`）：ResizeObserver 观察开始时会立刻回调一次，
// 签名相同就直接跳过，避免首屏每张封面白画两遍。
let lastSignature = ''

const seed = computed(() => {
  if (props.doc?.id) return String(props.doc.id)
  if (props.seed !== '' && props.seed !== null && props.seed !== undefined) return String(props.seed)
  return props.doc?.title || props.title || 'folio'
})

const kind = computed(() => props.doc?.kind || props.kind || 'article')

const label = computed(() => props.doc?.title || props.title || '')

const abstractText = computed(() => props.doc?.abstract || props.abstract || '')

const coverTags = computed(() => {
  const value = props.doc?.tags ?? props.tags
  return Array.isArray(value) ? value : []
})

const categoryName = computed(() => props.doc?.category?.name || props.category || '')

const alt = computed(() => {
  if (props.alt) return props.alt
  const title = props.doc?.title || props.title
  return title ? `《${title}》的手绘封面` : '手绘封面'
})

// signatureFor 生成用于绘制封面的稳定签名。
function signatureFor(el) {
  const cssWidth = el.clientWidth || el.getBoundingClientRect().width || 0
  const { w, h } = computeCoverSize(cssWidth, globalThis.devicePixelRatio || 1)
  return `${w}x${h}`
}

// render 将封面图案绘制到画布。
function render() {
  const el = canvas.value
  if (!el || !visible) return
  const cssWidth = el.clientWidth || el.getBoundingClientRect().width || 0
  const { w, h } = computeCoverSize(cssWidth, globalThis.devicePixelRatio || 1)
  lastSignature = `${w}x${h}`
  if (el.width !== w) el.width = w
  if (el.height !== h) el.height = h
  drawCover(el, {
    seed: seed.value,
    kind: kind.value,
    label: label.value,
    abstract: abstractText.value,
    tags: coverTags.value,
    category: categoryName.value,
    textless: props.textless,
  })
}

// scheduleRender 在视口尺寸变化时合并重绘请求。
function scheduleRender() {
  if (resizeTimer) clearTimeout(resizeTimer)
  resizeTimer = setTimeout(() => {
    resizeTimer = 0
    render()
  }, 150)
}

// reveal 在封面绘制完成后显示画布。
function reveal() {
  if (visible) return
  visible = true
  if (intersectionObserver) {
    intersectionObserver.disconnect()
    intersectionObserver = null
  }
  requestAnimationFrame(render)
}

onMounted(() => {
  const el = canvas.value
  if (!el) return

  if (typeof IntersectionObserver === 'undefined') {
    // 没有 IntersectionObserver 的环境（老 WebView、测试替身）退回立即绘制，
    // 只是失去首屏外的懒绘制，不能变成空白封面。
    visible = true
    requestAnimationFrame(render)
  } else {
    // 首屏外封面不画：进入 200px 预读区才真正开画布，保持 CSS 占位底。
    intersectionObserver = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) reveal()
      },
      { rootMargin: '200px' }
    )
    intersectionObserver.observe(el)
  }

  if (typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(() => {
      if (!visible) return
      const next = signatureFor(el)
      if (next === lastSignature) return
      scheduleRender()
    })
    resizeObserver.observe(el)
  }
})

onBeforeUnmount(() => {
  if (resizeObserver) resizeObserver.disconnect()
  if (intersectionObserver) intersectionObserver.disconnect()
  if (resizeTimer) clearTimeout(resizeTimer)
})

watch(
  () => [seed.value, kind.value, label.value, abstractText.value, coverTags.value.join('|'), categoryName.value, props.textless, ui.theme],
  () => nextTick(render)
)
</script>

<template>
  <canvas ref="canvas" class="cover-img" width="2" height="1" role="img" :aria-label="alt" />
</template>
