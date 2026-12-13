<script setup>
import { computed, nextTick, ref } from 'vue'
import { shortDate } from '../utils/format'
import { useModal } from '../composables/useModal'
import Icon from './Icon.vue'

// 随机漫游盲盒：点击「随机读一篇」先弹一张背朝卡，翻面揭晓后再决定「就这篇」。
// 动画 ≤400ms 仅 transform；减少动效时直接展示正面。Esc 关闭，键盘可完成全流程。
const props = defineProps({
  doc: { type: Object, default: null },
  poolSize: { type: Number, default: 0 }
})
const emit = defineEmits(['close', 'open', 'reroll'])

const open = ref(true)
const readButton = ref(null)
const flipped = ref(false)
const panel = ref(null)
const reduceMotion = typeof window !== 'undefined' && window.matchMedia
  ? window.matchMedia('(prefers-reduced-motion: reduce)').matches
  : false
if (reduceMotion) flipped.value = true

useModal(open, { containerRef: panel, onClose: () => emit('close') })

const title = computed(() => props.doc?.title || '')
const dateText = computed(() => {
  const at = props.doc?.publishedAt || props.doc?.createdAt
  return at ? shortDate(at) : ''
})

function flip() {
  flipped.value = true
  nextTick(() => readButton.value?.focus({ preventScroll: true }))
}

function readIt() {
  if (props.doc) emit('open', props.doc)
}
</script>

<template>
  <Teleport to="body">
    <Transition name="share-card" appear>
      <div v-if="open" class="revision-overlay" @mousedown.self="emit('close')">
        <section ref="panel" class="blind-reveal" role="dialog" aria-modal="true" aria-label="随机读一篇" tabindex="-1">
          <button type="button" class="icon-btn blind-close" aria-label="关闭" @click="emit('close')"><Icon name="close" :size="16" /></button>

          <div class="blind-card" :class="{ 'is-flipped': flipped }">
            <button type="button" class="blind-face blind-front" :inert="flipped" @click="flip" aria-label="翻开这张卡">
              <span class="blind-q">书签</span>
              <span class="blind-hint">翻签 · 遇见一篇文章</span>
            </button>
            <div class="blind-face blind-back" :inert="!flipped">
              <p class="blind-kicker">为你挑中</p>
              <h3>{{ title }}</h3>
              <p v-if="doc?.abstract" class="blind-abstract">{{ doc.abstract }}</p>
              <p v-if="dateText" class="blind-date">{{ dateText }}</p>
            </div>
          </div>

          <div class="blind-actions">
            <template v-if="flipped">
              <button ref="readButton" type="button" class="btn btn-primary btn-sm" @click="readIt">就这篇</button>
              <button type="button" class="btn btn-ghost btn-sm" @click="emit('reroll')">再抽一次</button>
            </template>
            <button v-else type="button" class="btn btn-ghost btn-sm" @click="flip">翻开</button>
          </div>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>
