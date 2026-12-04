<script setup>
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { api } from '../api/client'
import { useModal } from '../composables/useModal'
import Icon from './Icon.vue'

// 活文档：读者选中正文后浮出“问 AI”按钮，打开抽屉就本文追问。
// 后端 /api/ai/ask 的 docID 已限定检索范围到单篇（含私有文档越权校验）。
const props = defineProps({
  docId: { type: Number, required: true },
  docTitle: { type: String, default: '' }
})

const selectedText = ref('')
const toolbar = ref({ visible: false, x: 0, y: 0 })
const open = ref(false)
const panel = ref(null)
const question = ref('')
const answer = ref('')
const loading = ref(false)
const error = ref('')
let controller = null

useModal(open, {
  containerRef: panel,
  onClose: () => (open.value = false)
})

function onSelectionChange() {
  const sel = typeof window !== 'undefined' ? window.getSelection?.() : null
  const text = sel?.toString().trim() || ''
  if (!text || text.length < 4 || !sel.rangeCount) {
    toolbar.value.visible = false
    return
  }
  // 只在正文区域内才浮出按钮。
  const anchor = sel.anchorNode
  const host = anchor?.parentElement?.closest?.('.prose')
  if (!host) {
    toolbar.value.visible = false
    return
  }
  const rect = sel.getRangeAt(0).getBoundingClientRect()
  selectedText.value = text.slice(0, 500)
  toolbar.value = { visible: true, x: rect.left + rect.width / 2, y: rect.top - 8 }
}

function startAsk() {
  open.value = true
  toolbar.value.visible = false
  question.value = ''
  answer.value = ''
  error.value = ''
}

function buildPrompt() {
  const q = question.value.trim()
  if (selectedText.value) return `我选中了这段内容：「${selectedText.value}」。\n${q || '请围绕它解释一下。'}`
  return q
}

async function submit() {
  const q = buildPrompt()
  if (!q) {
    error.value = '请输入问题'
    return
  }
  controller?.abort()
  controller = new AbortController()
  loading.value = true
  answer.value = ''
  error.value = ''
  try {
    const res = await fetch('/api/ai/ask', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      credentials: 'same-origin',
      signal: controller.signal,
      body: JSON.stringify({ question: q, docID: props.docId, mode: 'strict' })
    })
    if (!res.ok) {
      const data = await res.json().catch(() => ({}))
      throw new Error(data.error || 'AI 回答失败')
    }
    const data = await res.json()
    answer.value = data.answer || '（没有返回内容）'
  } catch (err) {
    if (err?.name === 'AbortError') return
    error.value = err?.message || 'AI 回答失败'
  } finally {
    loading.value = false
  }
}

onMounted(() => document.addEventListener('selectionchange', onSelectionChange))
onBeforeUnmount(() => {
  document.removeEventListener('selectionchange', onSelectionChange)
  controller?.abort()
})
</script>

<template>
  <button
    v-if="toolbar.visible && !open"
    type="button"
    class="livedoc-toolbar"
    :style="{ left: toolbar.x + 'px', top: toolbar.y + 'px' }"
    @mousedown.prevent
    @click="startAsk"
  >
    <Icon name="spark" :size="13" /> 问 AI
  </button>

  <Transition name="lightbox-fade">
    <div v-if="open" class="livedoc-drawer" role="dialog" aria-modal="true" aria-label="就本文问 AI" @click.self="open = false">
      <div ref="panel" class="livedoc-panel" tabindex="-1">
        <header class="livedoc-head">
          <h3>就本文问 AI</h3>
          <button type="button" aria-label="关闭" @click="open = false"><Icon name="close" :size="18" /></button>
        </header>
        <blockquote v-if="selectedText" class="livedoc-quote">{{ selectedText }}</blockquote>
        <textarea
          v-model="question"
          class="livedoc-input"
          rows="3"
          placeholder="针对这段或本文提问…"
        ></textarea>
        <div class="livedoc-actions">
          <span class="livedoc-ai-label">AI 生成，仅供参考</span>
          <button type="button" class="btn btn-primary btn-sm" :disabled="loading" @click="submit">{{ loading ? '思考中…' : '提问' }}</button>
        </div>
        <p v-if="error" class="livedoc-error">{{ error }}</p>
        <div v-if="answer" class="livedoc-answer">{{ answer }}</div>
      </div>
    </div>
  </Transition>
</template>
