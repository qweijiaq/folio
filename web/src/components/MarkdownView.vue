<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { createApp } from 'vue'
import { renderMarkdown } from '../utils/markdown'
import { toast } from '../stores/toast'
import { useModal } from '../composables/useModal'
import Icon from './Icon.vue'
import CodeRunner from './CodeRunner.vue'
import { useDocLinks } from '../composables/useDocLinks'
import { STAMPS } from '../data/stamps'
import { anchorOf, quoteOf } from '../utils/anchor'
import { markCommentAnchors } from '../utils/commentAnchors'
import CodeExplain from './CodeExplain.vue'
import '../styles/markdown.css'

const props = defineProps({
  source: { type: String, default: '' },
  // 段落评论的 anchor 列表：有值时给对应段落/标题打高亮标记（B4）。
  commentAnchors: { type: Array, default: () => [] }
})
const emit = defineEmits(['toc', 'annotations'])

const { linkMap, loadDocLinks } = useDocLinks()
const lightbox = ref(null)
const lightboxPanel = ref(null)
const stampCard = ref(null)
const explainCode = ref(null)
// 选区浮按钮：选中正文一段时浮出「评这段」。
const quoteTip = ref(null)
const proseEl = ref(null)
const stampPanel = ref(null)

// 灯箱可从正文、分享卡片或历史版本之上打开：useModal 的滚动锁计数与
// modalStack 保证 Esc 只关最上层、全关后 body 恢复原值。
useModal(lightbox, { containerRef: lightboxPanel, onClose: closeLightbox })
// 印章小卡片：与灯箱共用 useModal 栈，Esc 只关最上层。
useModal(stampCard, { containerRef: stampPanel, onClose: () => (stampCard.value = null) })

// ── 渲染节流 ──────────────────────────────────────────────────
// Ask 页流式回答每来一个 token 就更新 source；旧实现每次整篇重跑 markdown-it +
// highlight.js，长回答是 O(n²)。这里把「渲染源」与「外面传进来的 source」解耦：
// 输入后最多每 120ms 渲染一次（rAF 对齐帧），且流式结束（source 不再变化）时补一帧终稿。
const renderSource = ref(props.source || '')
let renderTimer = 0
let lastRenderAt = 0

function scheduleRender() {
  if (renderTimer) return
  const now = performance.now()
  const wait = Math.max(0, 120 - (now - lastRenderAt))
  const fire = () => {
    renderTimer = 0
    lastRenderAt = performance.now()
    renderSource.value = props.source || ''
  }
  if (wait === 0) {
    renderTimer = window.requestAnimationFrame(fire)
  } else {
    renderTimer = window.setTimeout(fire, wait)
  }
}

watch(
  () => props.source,
  () => scheduleRender()
)
onBeforeUnmount(() => {
  if (renderTimer) {
    window.cancelAnimationFrame?.(renderTimer)
    window.clearTimeout(renderTimer)
    renderTimer = 0
  }
})

const rendered = computed(() => renderMarkdown(renderSource.value, linkMap.value))
// 已挂载的沙箱子应用，卸载时要统一 unmount，避免 iframe/监听泄漏。
const runnerApps = []

// 渲染后把 ```run:js 挂载点替换为 CodeRunner（沙箱 iframe）。v-html 无法直接放组件，
// 这里用 createApp 逐个挂载，并把 code/lang 作为 props 传入。
function mountRunners() {
  if (!proseEl.value) return
  proseEl.value.querySelectorAll('.code-runner-mount').forEach((node) => {
    if (node.dataset.mounted === '1') return
    node.dataset.mounted = '1'
    const lang = node.dataset.runLang || 'js'
    let code = ''
    try {
      code = decodeURIComponent(node.dataset.code || '')
    } catch {
      code = ''
    }
    const app = createApp(CodeRunner, { code, lang })
    app.mount(node)
    runnerApps.push(app)
  })
}

function unmountRunners() {
  while (runnerApps.length) {
    const app = runnerApps.pop()
    try {
      app.unmount()
    } catch {
      /* 宿主节点可能已被 v-html 替换 */
    }
  }
}

watch(
  () => rendered.value.html,
  () => {
    unmountRunners()
    nextTick(mountRunners)
  }
)
// 段落评论高亮：渲染完成或 anchor 列表变化后，给命中的段落/标题打标。
// 滚动跟随不在这里处理——高亮只是 CSS 背景，不改布局高度。
function paintCommentAnchors() {
  if (!proseEl.value) return
  markCommentAnchors(proseEl.value, props.commentAnchors || [])
}
watch(
  () => [rendered.value.html, props.commentAnchors],
  () => nextTick(paintCommentAnchors)
)
watch(
  () => rendered.value.toc,
  (toc) => emit('toc', toc),
  { immediate: true }
)
// 作者页边批注：正文渲染出的 annotations 上抛给详情页，由它放到右侧栏。
watch(
  () => rendered.value.annotations,
  (notes) => emit('annotations', notes || []),
  { immediate: true }
)

function openLightbox(image) {
  if (!image) return
  // 先把焦点落到被点的图片（img 带 tabindex），关闭时由 useModal 原样回焦
  image.focus?.({ preventScroll: true })
  lightbox.value = { src: image.currentSrc || image.src, alt: image.alt || '' }
}

function closeLightbox() {
  lightbox.value = null
}

function onKeydown(event) {
  if ((event.key === 'Enter' || event.key === ' ') && event.target.tagName === 'IMG') {
    event.preventDefault()
    openLightbox(event.target)
  }
}

function onSelectionChange() {
  const selection = window.getSelection?.()
  if (!selection || selection.isCollapsed || !proseEl.value) {
    quoteTip.value = null
    return
  }
  // 只认正文 prose 内的选区。
  const anchorNode = selection.anchorNode
  if (!anchorNode || !proseEl.value.contains(anchorNode)) {
    quoteTip.value = null
    return
  }
  const text = quoteOf(selection.toString())
  if (!text) {
    quoteTip.value = null
    return
  }
  // 取选区第一个矩形，并把浮按钮坐标夹到视口内（选中区域在屏幕边缘时也点得到）。
  const rects = selection.getRangeAt(0).getClientRects()
  const rect = rects.length ? rects[0] : selection.getRangeAt(0).getBoundingClientRect()
  const x = Math.min(window.innerWidth - 40, Math.max(40, rect.left + rect.width / 2))
  const y = Math.min(window.innerHeight - 10, Math.max(40, rect.top))
  quoteTip.value = { x, y, quote: text }
}

function applyQuote() {
  const selection = window.getSelection?.()
  if (!selection || !quoteTip.value) return
  const anchor = anchorOf(selection, proseEl.value)
  const quote = quoteTip.value.quote
  window.dispatchEvent(new CustomEvent('folio:quote-comment', { detail: { anchor, quote } }))
  quoteTip.value = null
  selection.removeAllRanges?.()
}

onMounted(() => {
  loadDocLinks()
  document.addEventListener('mouseup', onSelectionChange)
  document.addEventListener('selectionchange', onSelectionChange)
  nextTick(() => {
    mountRunners()
    paintCommentAnchors()
  })
})
onBeforeUnmount(() => {
  document.removeEventListener('mouseup', onSelectionChange)
  document.removeEventListener('selectionchange', onSelectionChange)
  unmountRunners()
})

function onClick(event) {
  const explain = event.target.closest('.code-explain')
  if (explain) {
    const block = explain.closest('.code-block')
    const codeEl = block?.querySelector('pre code')
    const lang = block?.querySelector('.code-lang')?.textContent || ''
    if (codeEl) explainCode.value = { code: codeEl.innerText, language: lang }
    return
  }
  const stamp = event.target.closest('.stamp')
  if (stamp) {
    const id = stamp.getAttribute('data-stamp')
    const data = STAMPS[id]
    if (data) stampCard.value = { label: data.label, story: data.story }
    return
  }
  const anchor = event.target.closest('.heading-anchor')
  if (anchor) {
    event.preventDefault()
    const id = (anchor.getAttribute('href') || '').replace(/^#/, '')
    if (!id) return
    const url = `${window.location.origin}${window.location.pathname}${window.location.search}#${id}`
    try {
      history.replaceState(null, '', `#${id}`)
    } catch {
      /* ignore */
    }
    if (!navigator.clipboard) {
      toast('当前浏览器不支持复制', 'error')
      return
    }
    navigator.clipboard
      .writeText(url)
      .then(() => toast('本节链接已复制'))
      .catch(() => toast('复制失败', 'error'))
    return
  }
  const image = event.target.closest('.prose img')
  if (image) {
    openLightbox(image)
    return
  }
  const toggle = event.target.closest('.code-toggle')
  if (toggle) {
    const block = toggle.closest('.code-block')
    if (!block) return
    const collapsed = block.classList.toggle('is-collapsed')
    toggle.textContent = collapsed ? '展开' : '收起'
    toggle.setAttribute('aria-expanded', String(!collapsed))
    return
  }
  const button = event.target.closest('.code-copy')
  if (!button) return
  const code = button.closest('.code-block')?.querySelector('code')?.innerText || ''
  if (!navigator.clipboard) {
    toast('当前浏览器不支持复制', 'error')
    return
  }
  navigator.clipboard
    .writeText(code)
    .then(() => {
      button.textContent = '已复制'
      window.setTimeout(() => {
        button.textContent = '复制'
      }, 1500)
    })
    .catch(() => toast('复制失败', 'error'))
}
</script>

<template>
  <div ref="proseEl" class="prose" v-html="rendered.html" @click="onClick" @keydown="onKeydown"></div>
  <button
    v-if="quoteTip"
    type="button"
    class="quote-tip"
    :style="{ left: `${quoteTip.x}px`, top: `${quoteTip.y}px` }"
    @mousedown.prevent
    @click="applyQuote"
  >评这段</button>
  <Teleport to="body">
    <Transition name="image-lightbox">
      <div
        v-if="lightbox"
        ref="lightboxPanel"
        class="image-lightbox"
        role="dialog"
        aria-modal="true"
        aria-label="图片预览"
        tabindex="-1"
        @mousedown.self="closeLightbox"
      >
        <button class="image-lightbox-close" type="button" aria-label="关闭图片预览" @click="closeLightbox">
          <Icon name="close" :size="18" />
        </button>
        <figure class="image-lightbox-figure">
          <img :src="lightbox.src" :alt="lightbox.alt" />
          <figcaption v-if="lightbox.alt">{{ lightbox.alt }}</figcaption>
        </figure>
        <a class="image-lightbox-link" :href="lightbox.src" target="_blank" rel="noopener">查看原图</a>
      </div>
    </Transition>
  </Teleport>
  <CodeExplain v-if="explainCode" :code="explainCode.code" :language="explainCode.language" @close="explainCode = null" />
  <Teleport to="body">
    <Transition name="share-card" appear>
      <div v-if="stampCard" class="revision-overlay" @mousedown.self="stampCard = null">
        <section ref="stampPanel" class="stamp-card" role="dialog" aria-modal="true" aria-label="创作幕后" tabindex="-1">
          <p class="stamp-card-eyebrow">手绘印章 · 幕后</p>
          <h3>{{ stampCard.label }}</h3>
          <p class="stamp-card-story">{{ stampCard.story }}</p>
          <button type="button" class="btn btn-ghost btn-sm" @click="stampCard = null">收下</button>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>
