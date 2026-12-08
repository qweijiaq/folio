<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import MarkdownView from './MarkdownView.vue'
import { createTranslator, TRANSLATE_LANGS } from '../composables/useTranslation'
import { auth } from '../stores/auth'
import Icon from './Icon.vue'

// 正文翻译：在原文与译文之间切换。未登录或未配置 Key 时入口置灰并说明原因。
// 译文以覆盖方式替换正文渲染，可随时切回原文；代码块由分块逻辑原样保留。
const props = defineProps({
  source: { type: String, default: '' },
  // 段落评论锚点：透传给正文渲染器做高亮（译文态不参与，锚点是原文内容哈希）。
  commentAnchors: { type: Array, default: () => [] }
})
const emit = defineEmits(['toc', 'annotations'])

const langs = [
  { key: 'en', label: 'EN' },
  { key: 'zh-CN', label: '中' },
  { key: 'ja', label: '日' }
]

const targetLang = ref('')
const translated = ref('')
const loading = ref(false)
const error = ref('')
let controller = null

const canTranslate = computed(() => Boolean(auth.user))
const active = computed(() => Boolean(targetLang.value && translated.value))

const displayed = computed(() => (active.value ? translated.value : props.source))

function reset() {
  targetLang.value = ''
  translated.value = ''
  error.value = ''
  controller?.abort()
  controller = null
}

async function pick(lang) {
  if (!canTranslate.value) return
  if (targetLang.value === lang) {
    reset()
    return
  }
  controller?.abort()
  controller = new AbortController()
  targetLang.value = lang
  translated.value = ''
  loading.value = true
  error.value = ''
  try {
    const translate = createTranslator({ signal: controller.signal })
    const full = await translate(props.source, lang)
    if (targetLang.value === lang) translated.value = full
  } catch (err) {
    if (err?.name === 'AbortError') return
    error.value = err?.message || '翻译失败，已保留原文'
    targetLang.value = ''
  } finally {
    loading.value = false
  }
}

onBeforeUnmount(() => controller?.abort())
</script>

<template>
  <div class="translate-wrap">
    <div class="translate-bar" role="group" aria-label="翻译正文">
      <Icon name="cloud" :size="14" />
      <span class="translate-label">翻译</span>
      <button
        v-for="lang in langs"
        :key="lang.key"
        type="button"
        class="translate-lang"
        :class="{ 'is-active': targetLang === lang.key }"
        :disabled="!canTranslate"
        :aria-pressed="targetLang === lang.key"
        @click="pick(lang.key)"
      >
        {{ lang.label }}
      </button>
      <button v-if="active" type="button" class="translate-lang translate-lang--reset" @click="reset">原文</button>
      <span v-if="loading" class="translate-status">翻译中…</span>
      <span v-else-if="!canTranslate" class="translate-status">登录后可用</span>
    </div>
    <p v-if="error" class="translate-error" role="status">{{ error }}</p>
    <p v-if="active" class="translate-notice">以下为 AI 生成译文，仅供参考。</p>
    <MarkdownView
      :source="displayed"
      :comment-anchors="active ? [] : commentAnchors"
      @toc="emit('toc', $event)"
      @annotations="emit('annotations', $event)"
    />
  </div>
</template>
