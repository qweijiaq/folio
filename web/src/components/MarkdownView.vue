<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { renderMarkdown } from '../utils/markdown'
import { toast } from '../stores/toast'
import { useModal } from '../composables/useModal'
import Icon from './Icon.vue'
import { useDocLinks } from '../composables/useDocLinks'
import { STAMPS } from '../data/stamps'
import CodeExplain from './CodeExplain.vue'
import '../styles/markdown.css'

const props = defineProps({
  source: { type: String, default: '' }
})
const emit = defineEmits(['toc'])

const { linkMap, loadDocLinks } = useDocLinks()
const lightbox = ref(null)
const lightboxPanel = ref(null)
const stampCard = ref(null)
const explainCode = ref(null)
const stampPanel = ref(null)

// 灯箱可从正文、分享卡片或历史版本之上打开：useModal 的滚动锁计数与
// modalStack 保证 Esc 只关最上层、全关后 body 恢复原值。
useModal(lightbox, { containerRef: lightboxPanel, onClose: closeLightbox })
// 印章小卡片：与灯箱共用 useModal 栈，Esc 只关最上层。
useModal(stampCard, { containerRef: stampPanel, onClose: () => (stampCard.value = null) })

const rendered = computed(() => renderMarkdown(props.source, linkMap.value))
watch(
  () => rendered.value.toc,
  (toc) => emit('toc', toc),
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

onMounted(loadDocLinks)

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
  <div class="prose" v-html="rendered.html" @click="onClick" @keydown="onKeydown"></div>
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
