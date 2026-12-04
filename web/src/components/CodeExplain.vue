<script setup>
import { computed, ref } from 'vue'
import { api } from '../api/client'
import { auth } from '../stores/auth'
import { useModal } from '../composables/useModal'
import Icon from './Icon.vue'

// AI 代码讲解浮层：逐行解释代码块。标注「AI 生成，仅供参考」。
// 无 Key/错误时在浮层内给出提示，不阻塞阅读；Esc 由 useModal 接管。
const props = defineProps({
  code: { type: String, default: '' },
  language: { type: String, default: '' }
})
const emit = defineEmits(['close'])

const panel = ref(null)
useModal(ref(true), { containerRef: panel, onClose: () => emit('close') })

const loading = ref(true)
const error = ref('')
const summary = ref('')
const lines = ref([])

const loggedIn = computed(() => Boolean(auth.user))

async function explain() {
  if (!props.code.trim()) {
    error.value = '没有可讲解的代码'
    loading.value = false
    return
  }
  loading.value = true
  error.value = ''
  try {
    const data = await api.post('/ai/explain-code', { code: props.code, language: props.language })
    summary.value = data.summary || ''
    lines.value = data.lines || []
  } catch (err) {
    error.value = err.message || '讲解失败，请稍后再试'
  } finally {
    loading.value = false
  }
}

// 挂载即请求；未登录直接提示先登录。
if (loggedIn.value) explain()
else {
  loading.value = false
  error.value = '登录后才能使用 AI 代码讲解。'
}
</script>

<template>
  <Teleport to="body">
    <Transition name="share-card" appear>
      <div class="revision-overlay" @mousedown.self="emit('close')">
        <section ref="panel" class="code-explain-panel" role="dialog" aria-modal="true" aria-label="AI 代码讲解" tabindex="-1">
          <header class="code-explain-head">
            <div>
              <span class="eyebrow">AI 讲解 · 仅供参考</span>
              <h2>逐行解释</h2>
            </div>
            <button class="icon-btn" type="button" aria-label="关闭" @click="emit('close')"><Icon name="close" :size="18" /></button>
          </header>

          <p v-if="loading" class="muted loading-line">正在让 AI 读代码…</p>
          <p v-else-if="error" class="code-explain-error">{{ error }}</p>
          <template v-else>
            <p v-if="summary" class="code-explain-summary">{{ summary }}</p>
            <ol class="code-explain-list">
              <li v-for="item in lines" :key="item.line" class="code-explain-row">
                <span class="code-explain-no">{{ item.line }}</span>
                <code class="code-explain-code">{{ item.code }}</code>
                <span class="code-explain-note">{{ item.note }}</span>
              </li>
            </ol>
            <p class="code-explain-foot">AI 生成，仅供参考；以代码本身为准。</p>
          </template>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>
