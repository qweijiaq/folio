<script setup>
import { computed, ref } from 'vue'
import { useModal } from '../composables/useModal'
import CoverImage from './CoverImage.vue'
import Icon from './Icon.vue'

// 随机漫游盲盒：点击「随机读一篇」先弹一张背朝卡，翻面揭晓后再决定「就这篇」。
// 动画 ≤400ms 仅 transform；减少动效时直接展示正面。Esc 关闭，键盘可完成全流程。
const props = defineProps({
  doc: { type: Object, default: null },
  poolSize: { type: Number, default: 0 }
})
const emit = defineEmits(['close', 'open', 'reroll'])

const open = ref(true)
const flipped = ref(false)
const panel = ref(null)
const reduceMotion = typeof window !== 'undefined' && window.matchMedia
  ? window.matchMedia('(prefers-reduced-motion: reduce)').matches
  : false
if (reduceMotion) flipped.value = true

useModal(open, { containerRef: panel, onClose: () => emit('close') })

const title = computed(() => props.doc?.title || '')

function flip() {
  flipped.value = true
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
          <p class="blind-reveal-eyebrow">{{ flipped ? '揭晓' : '盲盒' }}</p>

          <div class="blind-card" :class="{ 'is-flipped': flipped }">
            <div class="blind-face blind-front" @click="flip" @keydown.enter.prevent="flip" role="button" tabindex="0" aria-label="翻开这张卡">
              <span class="blind-q">?</span>
              <span class="blind-hint">点一下翻开</span>
            </div>
            <div class="blind-face blind-back">
              <CoverImage v-if="doc" :doc="doc" class="blind-cover" />
              <h3>{{ title }}</h3>
            </div>
          </div>

          <div class="blind-actions">
            <template v-if="flipped">
              <button type="button" class="btn btn-primary btn-sm" @click="readIt">就这篇</button>
              <button type="button" class="btn btn-ghost btn-sm" @click="emit('reroll')">再抽一次</button>
            </template>
            <button v-else type="button" class="btn btn-ghost btn-sm" @click="flip">翻开</button>
            <button type="button" class="icon-btn blind-close" aria-label="关闭" @click="emit('close')"><Icon name="close" :size="18" /></button>
          </div>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>
