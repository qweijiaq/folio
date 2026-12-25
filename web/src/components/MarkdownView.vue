<script setup>
import { computed, defineAsyncComponent, shallowRef, useId, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { renderMarkdown } from '../utils/markdown'
import { ui } from '../stores/ui'
import { enhanceMarkdown } from '../utils/markdownRich'
import { toast } from '../stores/toast'
import { useModal } from '../composables/useModal'
import FootnotePreview from './FootnotePreview.vue'
import Icon from './Icon.vue'
import { useDocLinks } from '../composables/useDocLinks'
import '../styles/markdown.css'

const props = defineProps({
  source: { type: String, default: '' },
  articleNotes: Boolean,
  bibliography: Boolean,
  citationCount: Number,
  citePrefix: String
})
const emit = defineEmits(['toc', 'annotations'])

const { linkMap, loadDocLinks } = useDocLinks()
const lightbox = ref(null)
const lightboxPanel = ref(null)

// 灯箱可从正文或历史版本之上打开：useModal 的滚动锁计数与
// modalStack 保证 Esc 只关最上层、全关后 body 恢复原值。
useModal(lightbox, { containerRef: lightboxPanel, onClose: closeLightbox })

// ── 渲染节流 ──────────────────────────────────────────────────
// Ask 页流式回答每来一个 token 就更新 source；旧实现每次整篇重跑 markdown-it +
// highlight.js，长回答是 O(n²)。这里把「渲染源」与「外面传进来的 source」解耦：
// 输入后最多每 120ms 渲染一次（rAF 对齐帧），且流式结束（source 不再变化）时补一帧终稿。
const renderSource = ref(props.source || '')
let renderTimer = 0
let lastRenderAt = 0

// scheduleRender 合并 Markdown 的多次重渲染请求。
function scheduleRender() {
  if (renderTimer) return
  const now = performance.now()
  const wait = Math.max(0, 120 - (now - lastRenderAt))
  // fire 在渲染完成后派发渲染事件。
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

const instance = useId()
const rendered = computed(() => renderMarkdown(renderSource.value, linkMap.value, instance, props))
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

const prose = ref(null)
// 只把 Vue 组件挂到本篇 Markdown 生成的占位节点。正文重新排版时目标节点会更换。
const ReadingFigure = defineAsyncComponent(() => import('./ReadingFigure.vue'))
const stages = shallowRef([])
let revision = 0
watch([prose, rendered], ([root, result]) => {
  if (!root || !result.figures.length) {
    stages.value = []
    return
  }
  const nodes = root.querySelectorAll('.md-stage[data-figure]')
  stages.value = Array.from(nodes, target => {
    const index = Number(target.dataset.figure)
    const figure = result.figures[index]
    const last = stages.value[index]
    if (last?.target === target && JSON.stringify(last.figure) === JSON.stringify(figure)) return last
    return { key: ++revision, target, figure }
  })
}, { flush: 'post' })

const diagramCache = new Map()
watch([prose, () => rendered.value.html, () => ui.theme], ([root], _, cleanup) => {
  if (!root) return
  const controller = new AbortController()
  cleanup(() => controller.abort())
  enhanceMarkdown(root, controller.signal, diagramCache)
}, { flush: 'post' })

// openLightbox 打开正文图片预览。
function openLightbox(image) {
  if (!image) return
  // 先把焦点落到被点的图片（img 带 tabindex），关闭时由 useModal 原样回焦
  image.focus?.({ preventScroll: true })
  lightbox.value = { src: image.currentSrc || image.src, alt: image.alt || '' }
}

// closeLightbox 关闭图片预览。
function closeLightbox() {
  lightbox.value = null
}

// onKeydown 处理图片预览的键盘操作。
function onKeydown(event) {
  if ((event.key === 'Enter' || event.key === ' ') && event.target.tagName === 'IMG') {
    event.preventDefault()
    openLightbox(event.target)
  }
}

onMounted(() => {
  loadDocLinks()
})

// onClick 处理正文内的链接、图片与代码块交互。
function onClick(event) {
  const fold = event.target.closest('.md-fold-toggle')
  if (fold) {
    const body = fold.nextElementSibling
    body.hidden = !body.hidden
    fold.setAttribute('aria-expanded', String(!body.hidden))
    return
  }
  const anchor = event.target.closest('.heading-anchor')
  if (anchor) {
    event.preventDefault()
    const id = (anchor.getAttribute('href') || '').replace(/^#/, '')
    if (!id) return
    const url = `${window.location.origin}${window.location.pathname}${window.location.search}#${id}`
    try {
      history.replaceState(history.state, '', `#${id}`)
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
  const code = button.closest('.code-block')?.querySelector('code')?.textContent || ''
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
  <div ref="prose" class="prose" v-html="rendered.html" @click="onClick" @keydown="onKeydown"></div>
  <Teleport v-for="stage in stages" :key="stage.key" :to="stage.target">
    <ReadingFigure :figure="stage.figure" />
  </Teleport>
  <FootnotePreview v-if="rendered.html.includes('footnote-ref') || (articleNotes && rendered.annotations.length)"
    :root="prose" :html="rendered.html" :annotations="rendered.annotations" />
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
        <a v-if="!lightbox.src.startsWith('data:')" class="image-lightbox-link" :href="lightbox.src" target="_blank" rel="noopener">查看原图</a>
      </div>
    </Transition>
  </Teleport>
</template>
