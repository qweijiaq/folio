<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import { toast } from '../stores/toast'
import { usePageMeta } from '../composables/usePageMeta'
import MarkdownView from '../components/MarkdownView.vue'
import PasswordInput from '../components/PasswordInput.vue'
import EmptyState from '../components/EmptyState.vue'
import Icon from '../components/Icon.vue'
import SelectBox from '../components/SelectBox.vue'
import { citeId, citedNumbers, sourceUrl } from '../utils/citations'
import '../styles/pages/ask.css'
import '../styles/pages/site-misc.css'

usePageMeta(() => ({ title: '问 AI', description: '用自己的 API Key 向知微知识库提问', noindex: true }))

const route = useRoute()
const router = useRouter()
const KEY_PREFIX = 'folio.ai.key.'
const PROVIDER_STORAGE = 'folio.ai.provider'
const CUSTOM_MODEL = '__custom__'

const providers = ref([])
const aiMeta = ref(null)
const savedKeys = ref({})
const rememberKey = ref(false)
const providerId = ref('')
const apiKey = ref('')
const model = ref('')
const customModel = ref('')
const mode = ref('strict')
const question = ref('')
const thread = ref([])
const contextDoc = ref(null)
const feedbackSending = ref('')
const loading = ref(false)
const loadingStage = ref('')
const providersLoading = ref(true)
const providersError = ref('')
const error = ref('')
const threadEl = ref(null)
let abortController = null

const examples = [
  '这个站点怎么发布一篇文章？',
  '邀请注册和公开注册有什么区别？',
  '私信、收藏和关注的隐私怎么设置？',
  '站点的七牛云存储怎么配置？'
]

const currentProvider = computed(() => providers.value.find((item) => item.id === providerId.value) || null)
const isLocalProvider = computed(() => Boolean(currentProvider.value?.local))
const selectedModel = computed(() => (model.value === CUSTOM_MODEL ? customModel.value.trim() : model.value))
const providerOptions = computed(() => providers.value.map((provider) => ({ value: provider.id, label: provider.name })))
// 拉取到的实时模型列表（按 provider 缓存）；为空时回退到内置建议列表。
const fetchedModels = ref({})
const fetchingModels = ref(false)
const fetchError = ref('')
const fetchNote = ref('')
const modelSelectOptions = computed(() => {
  const fetched = fetchedModels.value[providerId.value]
  const list = fetched && fetched.length
    ? fetched.map((id) => ({ value: id, label: id }))
    : (currentProvider.value?.models || []).map((item) => ({
        value: item.id,
        label: item.note ? `${item.name}（${item.note}）` : item.name
      }))
  return [...list, { value: CUSTOM_MODEL, label: '其他模型（手动输入）' }]
})
const knowledge = computed(() => aiMeta.value?.knowledge || {})
const hasSavedKey = computed(() => Boolean(savedKeys.value[providerId.value]))

function readKey(id) {
  try {
    return sessionStorage.getItem(KEY_PREFIX + id) || ''
  } catch {
    return ''
  }
}

function storeKey(id, value) {
  if (!id) return
  try {
    if (value.trim()) sessionStorage.setItem(KEY_PREFIX + id, value.trim())
    else sessionStorage.removeItem(KEY_PREFIX + id)
  } catch {
    /* 隐私模式下可能不可用，不影响本次提问 */
  }
}

function readProviderPref() {
  try {
    return localStorage.getItem(PROVIDER_STORAGE) || ''
  } catch {
    return ''
  }
}

function saveProviderPref(id) {
  try {
    localStorage.setItem(PROVIDER_STORAGE, id)
  } catch {
    /* ignore */
  }
}

function providerName(id) {
  return providers.value.find((item) => item.id === id)?.name || id
}

function modeLabel(value) {
  return value === 'expanded' ? '通用知识' : '严格站内'
}

function sourceKindLabel(kind) {
  if (kind === 'help') return '站点帮助'
  if (kind === 'faq') return '问答'
  if (kind === 'doc') return '文档'
  return '文章'
}

// 回答里被 [n] 引用到的编号：证据列表据此把未被引用的条目弱化。
function citedOf(message) {
  return citedNumbers(message?.content)
}

function isCited(message, index) {
  return citedOf(message).includes(index + 1)
}

// 点正文里的 [n]：目标证据默认是 <details> 收起状态，浏览器只会滚过去而看不到内容，
// 这里顺手展开它，再滚到列表位置。
async function onAnswerClick(event) {
  const link = event.target.closest?.('a.cite')
  if (!link) return
  const id = (link.getAttribute('href') || '').replace(/^#/, '')
  if (!id) return
  event.preventDefault()
  const target = document.getElementById(id)
  if (!target) return
  if (target.tagName === 'DETAILS') target.open = true
  await nextTick()
  target.scrollIntoView({ block: 'center', behavior: 'smooth' })
}

function resetForProvider(id) {
  const provider = providers.value.find((item) => item.id === id)
  providerId.value = id
  apiKey.value = readKey(id)
  // 已拉取过的模型列表优先，避免切回该服务商时又跳回「第一个内置项」。
  const cached = fetchedModels.value[id]
  model.value = (cached && cached.length ? cached[0] : provider?.models?.[0]?.id) || CUSTOM_MODEL
  customModel.value = ''
  fetchError.value = ''
  fetchNote.value = ''
  // 本站已存该服务商的 Key 时默认勾选「记住 Key」，与「已保存」横幅保持一致。
  rememberKey.value = Boolean(savedKeys.value[id])
  saveProviderPref(id)
}

async function fetchModels() {
  if (!currentProvider.value || fetchingModels.value) return
  fetchingModels.value = true
  fetchError.value = ''
  fetchNote.value = ''
  try {
    const id = providerId.value
    // 只带用户当前输入框里的 Key；留空时后端会回落到已加密保存的 Key。
    const data = await api.get('/ai/models', { provider: id, apiKey: apiKey.value.trim() })
    if (data.error) {
      fetchError.value = data.error
      return
    }
    const models = Array.isArray(data.models) ? data.models : []
    if (!models.length) {
      fetchError.value = '服务没有返回可用的模型'
      return
    }
    fetchedModels.value = { ...fetchedModels.value, [id]: models }
    fetchNote.value = data.note || `已拉取 ${models.length} 个模型`
    // 当前选中的模型不在新列表里时，切到第一个，避免提交一个不存在的模型。
    if (model.value !== CUSTOM_MODEL && !models.includes(model.value)) {
      model.value = models[0]
    }
  } catch (err) {
    fetchError.value = err.message || '拉取模型列表失败'
  } finally {
    fetchingModels.value = false
  }
}

function onProviderChange(id) {
  storeKey(providerId.value, apiKey.value)
  error.value = ''
  resetForProvider(id)
}

async function loadProviders() {
  try {
    const data = await api.get('/ai/providers')
    providers.value = data.providers || []
    if (!providers.value.length) {
      providersError.value = '暂时没有可用的 AI 服务商'
      return
    }
    const preferred = readProviderPref()
    const initial = providers.value.find((item) => item.id === preferred) || providers.value[0]
    resetForProvider(initial.id)
  } catch (err) {
    providersError.value = err.message || '加载 AI 服务商失败'
  } finally {
    providersLoading.value = false
  }
}

async function loadContextDoc() {
  const id = Number(route.query.doc || 0)
  if (!id) {
    contextDoc.value = null
    return
  }
  try {
    const data = await api.get(`/docs/${id}`)
    contextDoc.value = { id: data.doc.id, title: data.doc.title, kind: data.doc.kind }
  } catch {
    contextDoc.value = null
  }
}

function clearContext() {
  contextDoc.value = null
  const query = { ...route.query }
  delete query.doc
  router.replace({ name: 'ask', query })
}

async function loadMeta() {
  try {
    aiMeta.value = await api.get('/ai/meta')
  } catch {
    /* 知识库信息加载失败不影响提问 */
  }
}

async function loadSavedKeys() {
  try {
    const data = await api.get('/ai/keys')
    savedKeys.value = data.saved || {}
    if (hasSavedKey.value) rememberKey.value = true
  } catch {
    savedKeys.value = {}
  }
}

watch(apiKey, (value) => storeKey(providerId.value, value))

onMounted(async () => {
  await loadProviders()
  await Promise.all([loadMeta(), loadSavedKeys(), loadContextDoc()])
})

watch(() => route.query.doc, loadContextDoc)

function useExample(text) {
  question.value = text
  nextTick(() => document.querySelector('#ask-question')?.focus())
}

async function clearKey() {
  const provider = providerId.value
  apiKey.value = ''
  storeKey(provider, '')
  if (savedKeys.value[provider]) {
    try {
      await api.del(`/ai/keys/${encodeURIComponent(provider)}`)
      savedKeys.value = { ...savedKeys.value, [provider]: false }
      toast('已清除保存的 API Key')
      return
    } catch (err) {
      toast(err.message || '清除保存的 Key 失败', 'error')
      return
    }
  }
  toast('已清除当前标签页的 API Key')
}

function buildHistory() {
  return thread.value
    .filter((item) => item.role === 'user' || item.role === 'assistant')
    .filter((item) => !item.pending && item.content?.trim())
    .slice(-6)
    .map((item) => ({ role: item.role, content: item.content }))
}

// 流式跟随：只有用户本来就贴在底部时才自动滚（否则中途回看会被不断拽回）。
// 旧实现直接 scrollTop = scrollHeight，而桌面端 thread 没有限高、不是滚动容器，
// 这行等于 no-op；现在容器限高（见 ask.css），并加了一个 stickyToBottom 开关。
const stickyToBottom = ref(true)

function updateSticky() {
  const el = threadEl.value
  if (!el) return
  // 距底部 80px 内都算「在看最新内容」。
  stickyToBottom.value = el.scrollHeight - el.scrollTop - el.clientHeight < 80
}

async function scrollThread() {
  await nextTick()
  const el = threadEl.value
  if (el && stickyToBottom.value) el.scrollTop = el.scrollHeight
}

function applyStreamEvent(raw, assistant) {
  let event = 'message'
  const dataLines = []
  for (const line of raw.split('\n')) {
    if (line.startsWith('event:')) event = line.slice(6).trim()
    else if (line.startsWith('data:')) dataLines.push(line.slice(5).trim())
  }
  if (!dataLines.length) return
  let payload
  try {
    payload = JSON.parse(dataLines.join('\n'))
  } catch {
    return
  }
  if (event === 'meta') {
    assistant.sources = payload.sources || []
    assistant.provider = payload.provider || assistant.provider
    assistant.model = payload.model || assistant.model
    assistant.mode = payload.mode || assistant.mode
    assistant.retrieved = payload.retrieved || 0
    loadingStage.value = assistant.retrieved
      ? `已找到 ${assistant.retrieved} 段资料，正在生成回答…`
      : '正在生成回答…'
  } else if (event === 'delta') {
    assistant.content += payload.text || ''
    loadingStage.value = '正在生成回答…'
    scrollThread()
  } else if (event === 'done') {
    if (!assistant.content && payload.answer) assistant.content = payload.answer
    assistant.pending = false
    // 服务端触到 max_tokens 或超时会把部分回答当 done 返回，并带 truncated 标记。
    // 不标出来，用户会把半截回答当成完整答案。
    assistant.truncated = Boolean(payload.truncated)
    loadingStage.value = ''
  } else if (event === 'error') {
    assistant.error = payload.error || '生成回答失败'
    assistant.pending = false
    loadingStage.value = ''
  }
}

async function readStream(response, assistant) {
  const reader = response.body?.getReader()
  if (!reader) throw new Error('当前浏览器不支持流式回答')
  const decoder = new TextDecoder()
  let buffer = ''
  while (true) {
    const { done, value } = await reader.read()
    if (done) break
    buffer += decoder.decode(value, { stream: true }).replace(/\r\n/g, '\n')
    let split = buffer.indexOf('\n\n')
    while (split >= 0) {
      const raw = buffer.slice(0, split)
      buffer = buffer.slice(split + 2)
      applyStreamEvent(raw, assistant)
      split = buffer.indexOf('\n\n')
    }
  }
  if (buffer.trim()) applyStreamEvent(buffer, assistant)
}

async function ask() {
  error.value = ''
  const key = apiKey.value.trim()
  const text = question.value.trim()
  const name = currentProvider.value?.name || '所选服务商'
  const chosenModel = selectedModel.value
  if (!providers.value.length) {
    error.value = providersError.value || 'AI 服务商还没有加载完成'
    return
  }
  // 本地推理服务（Ollama / LM Studio）不需要 Key，跳过这项校验。
  if (!isLocalProvider.value && !key && !hasSavedKey.value) {
    error.value = `请先填写你自己的 ${name} API Key；勾选「记住 Key」可加密保存到本站，之后留空即可提问`
    return
  }
  if (!text) {
    error.value = '请先写下问题'
    return
  }
  if (!chosenModel) {
    error.value = '请填写要使用的模型名称'
    return
  }
  if (key) {
    storeKey(providerId.value, key)
    if (rememberKey.value) {
      try {
        await api.put('/ai/keys', { provider: providerId.value, apiKey: key })
        savedKeys.value = { ...savedKeys.value, [providerId.value]: true }
        apiKey.value = ''
      } catch (err) {
        toast(err.message || 'Key 保存失败，本次仍会使用你输入的 Key', 'error')
      }
    }
  }
  const history = buildHistory()
  thread.value.push({ role: 'user', content: text })
  const assistant = {
    role: 'assistant',
    content: '',
    sources: [],
    provider: providerId.value,
    model: chosenModel,
    mode: mode.value,
    retrieved: 0,
    pending: true,
    truncated: false,
    error: '',
    feedback: ''
  }
  thread.value.push(assistant)
  question.value = ''
  loading.value = true
  loadingStage.value = '正在检索站内资料…'
  scrollThread()

  abortController = new AbortController()
  try {
    const response = await fetch('/api/ai/ask/stream', {
      method: 'POST',
      headers: {
        Accept: 'text/event-stream',
        'Content-Type': 'application/json'
      },
      credentials: 'same-origin',
      body: JSON.stringify({
        question: text,
        apiKey: key,
        provider: providerId.value,
        model: chosenModel,
        mode: mode.value,
        docID: contextDoc.value?.id || undefined,
        history
      }),
      signal: abortController.signal
    })
    if (!response.ok) {
      let message = 'AI 问答失败'
      try {
        const data = await response.json()
        message = data.error || message
      } catch {
        /* ignore */
      }
      throw new Error(message)
    }
    await readStream(response, assistant)
    if (!assistant.content && !assistant.error) {
      assistant.error = '服务商没有返回有效回答'
    }
  } catch (err) {
    if (err.name === 'AbortError') {
      assistant.content = assistant.content || ''
      assistant.error = assistant.error || '已停止生成'
    } else {
      assistant.error = err.message || 'AI 问答失败'
    }
  } finally {
    assistant.pending = false
    loading.value = false
    loadingStage.value = ''
    abortController = null
    scrollThread()
  }
}

async function sendFeedback(message, helpful) {
  if (message.feedback || feedbackSending.value) return
  const index = thread.value.indexOf(message)
  const question = [...thread.value.slice(0, index)].reverse().find((item) => item.role === 'user')?.content || ''
  if (!question || !message.content) return
  const key = `${index}-${helpful ? 'up' : 'down'}`
  feedbackSending.value = key
  try {
    await api.post('/ai/feedback', {
      provider: message.provider,
      model: message.model,
      question,
      answer: message.content,
      helpful
    })
    message.feedback = helpful ? 'up' : 'down'
    toast(helpful ? '谢谢，已记录这条回答有帮助' : '已记录，之后会继续改进')
  } catch (err) {
    toast(err.message || '反馈保存失败', 'error')
  } finally {
    feedbackSending.value = ''
  }
}

function stopAsk() {
  if (abortController) abortController.abort()
}

function clearThread() {
  if (abortController) abortController.abort()
  thread.value = []
  error.value = ''
  loading.value = false
  loadingStage.value = ''
}

onBeforeUnmount(() => {
  if (abortController) abortController.abort()
})
</script>

<template>
  <div class="page ask-page">
    <header class="page-hero container">
      <span class="eyebrow">检索 · 提问</span>
      <h1>问 AI</h1>
      <p class="page-lede">向这个站点里的文章、文档和功能说明提问。AI 先检索站内资料，再结合你选择的服务商回答。</p>
    </header>

    <div class="container ask-layout">
      <section class="panel ask-form-panel">
        <header class="panel-head">
          <div class="ask-panel-title">
            <h2>对话</h2>
            <button v-if="thread.length" class="text-link" type="button" @click="clearThread">清空对话</button>
          </div>
          <p>未勾选「记住 Key」时，API Key 只保存在当前浏览器标签页，提交时仅用于本次调用所选服务商，不会保存在服务器；勾选后，Key 会加密保存在站点服务端，下次登录后留空即可直接使用，可随时清除。</p>
        </header>

        <div v-if="aiMeta" class="ask-coverage">
          <span class="ask-coverage-label">知识库覆盖</span>
          <span>{{ knowledge.articles || 0 }} 篇文章 · {{ knowledge.docs || 0 }} 篇文档 · {{ knowledge.help || 0 }} 条站点帮助</span>
          <RouterLink to="/about">查看关于页</RouterLink>
        </div>

        <div v-if="contextDoc" class="ask-context">
          <Icon name="spark" :size="15" />
          <span>
            正在针对
            <RouterLink :to="`/${contextDoc.kind === 'doc' ? 'docs' : 'articles'}/${contextDoc.id}`">《{{ contextDoc.title }}》</RouterLink>
            提问
          </span>
          <button type="button" class="text-link" @click="clearContext">取消</button>
        </div>

        <form class="ask-form" @submit.prevent="ask">
          <div class="field">
            <label for="ask-provider">服务商</label>
            <SelectBox
              id="ask-provider"
              :model-value="providerId"
              :options="providerOptions"
              :disabled="providersLoading || !providers.length"
              @update:model-value="onProviderChange"
            />
            <span v-if="providersLoading" class="hint">正在加载服务商…</span>
            <span v-else-if="providersError" class="form-error">{{ providersError }}</span>
            <span v-else class="hint">本站不提供 Key。请选择你有账号的服务商，费用由你的账号承担。</span>
          </div>

          <div v-if="!isLocalProvider" class="field">
            <label for="ask-key">{{ currentProvider?.name || '' }} API Key</label>
            <div class="ask-key-row">
              <PasswordInput
                id="ask-key"
                v-model="apiKey"
                autocomplete="off"
                :placeholder="hasSavedKey ? '已保存，可留空直接提问' : (currentProvider?.keyHint || 'sk-...')"
              />
              <button v-if="apiKey || hasSavedKey" class="text-link" type="button" @click="clearKey">清除</button>
            </div>
            <span v-if="hasSavedKey" class="hint ask-key-saved">
              <Icon name="check" :size="13" />
              已加密保存在本站，可留空直接提问；勾选「记住 Key」并输入新 Key 会覆盖。
              <a v-if="currentProvider?.consoleURL" :href="currentProvider.consoleURL" target="_blank" rel="noopener noreferrer">获取 Key</a>
            </span>
            <span v-else class="hint">
              只保存在当前标签页；勾选下方选项后才会加密保存到本站。
              <a v-if="currentProvider?.consoleURL" :href="currentProvider.consoleURL" target="_blank" rel="noopener noreferrer">获取 Key</a>
            </span>
            <label class="ask-remember">
              <input v-model="rememberKey" type="checkbox" />
              <span>记住 Key，加密保存在本站服务端，可随时清除</span>
            </label>
          </div>

          <div v-else class="field">
            <span class="ask-field-label">本地推理</span>
            <p class="hint">本地服务不需要 API Key，请求会发往服务器本机的推理端口。请确认该服务已在服务器上运行。</p>
          </div>

          <div class="field">
            <label for="ask-model">模型</label>
            <div class="ask-model-row">
              <SelectBox id="ask-model" v-model="model" :options="modelSelectOptions" :disabled="!currentProvider" />
              <button
                type="button"
                class="btn btn-ghost btn-sm ask-fetch-models"
                :disabled="fetchingModels || !currentProvider"
                @click="fetchModels"
              >
                {{ fetchingModels ? '拉取中…' : '拉取模型列表' }}
              </button>
            </div>
            <span v-if="fetchError" class="form-error">{{ fetchError }}</span>
            <span v-else-if="fetchNote" class="hint">{{ fetchNote }}</span>
            <input
              v-if="model === CUSTOM_MODEL"
              v-model="customModel"
              class="ask-custom-model"
              type="text"
              maxlength="100"
              placeholder="例如 deepseek-chat"
              aria-label="自定义模型名称"
            />
          </div>

          <div class="field">
            <span class="ask-field-label">回答模式</span>
            <div class="ask-mode" role="group" aria-label="回答模式">
              <button type="button" :class="{ active: mode === 'strict' }" @click="mode = 'strict'">
                严格站内
                <small>只依据站内资料</small>
              </button>
              <button type="button" :class="{ active: mode === 'expanded' }" @click="mode = 'expanded'">
                通用知识
                <small>不足时补充站外常识</small>
              </button>
            </div>
          </div>

          <div class="field">
            <label for="ask-question">{{ thread.length ? '继续追问' : '问题' }}</label>
            <textarea
              id="ask-question"
              v-model="question"
              rows="4"
              maxlength="500"
              :placeholder="thread.length ? '基于上面的回答继续问…' : '例如：这个站点怎么发布一篇文章？'"
            ></textarea>
            <span class="hint">{{ question.length }} / 500 · 会先从站内内容中检索相关资料</span>
          </div>

          <div v-if="!thread.length" class="ask-examples">
            <span>试试：</span>
            <button v-for="text in examples" :key="text" type="button" class="tag" @click="useExample(text)">{{ text }}</button>
          </div>

          <p v-if="error" class="form-error">{{ error }}</p>

          <div class="ask-submit-row">
            <button class="btn btn-primary btn-block" type="submit" :disabled="loading || providersLoading || !currentProvider">
              <Icon name="spark" :size="16" />
              {{ loading ? '正在回答…' : thread.length ? '继续提问' : '提问' }}
            </button>
            <button v-if="loading" class="btn btn-ghost btn-sm ask-stop" type="button" @click="stopAsk">停止</button>
          </div>
        </form>
      </section>

      <section class="panel ask-answer-panel">
        <header class="panel-head">
          <div class="ask-panel-title">
            <h2>回答</h2>
            <span v-if="thread.length" class="hint">{{ thread.filter((item) => item.role === 'user').length }} 轮对话</span>
          </div>
          <p v-if="loading">{{ loadingStage }}</p>
          <p v-else>回答会显示在这里，每轮都会重新检索站内资料。</p>
        </header>

        <div v-if="thread.length" ref="threadEl" class="ask-thread" @scroll.passive="updateSticky">
          <div v-for="(message, index) in thread" :key="index" class="ask-message" :class="`ask-message--${message.role}`">
            <template v-if="message.role === 'user'">
              <div class="ask-user-bubble">{{ message.content }}</div>
            </template>
            <template v-else>
              <div class="ask-answer-meta">
                <span class="badge">{{ modeLabel(message.mode) }}</span>
                <span v-if="message.provider">{{ providerName(message.provider) }} · {{ message.model }}</span>
                <span v-if="message.retrieved"> · {{ message.retrieved }} 个来源</span>
              </div>
              <p v-if="message.pending && !message.content" class="muted loading-line">{{ loadingStage || '正在生成回答…' }}</p>
              <div v-if="message.content" class="ask-answer" @click="onAnswerClick">
                <MarkdownView :source="message.content" />
              </div>
              <p v-if="message.error" class="form-error">{{ message.error }}</p>
              <div v-if="message.content && !message.pending && !message.error" class="ask-feedback">
                <span>这条回答有帮助吗？</span>
                <button
                  type="button"
                  :class="{ active: message.feedback === 'up' }"
                  :disabled="Boolean(message.feedback) || Boolean(feedbackSending)"
                  @click="sendFeedback(message, true)"
                >
                  有帮助
                </button>
                <button
                  type="button"
                  :class="{ active: message.feedback === 'down' }"
                  :disabled="Boolean(message.feedback) || Boolean(feedbackSending)"
                  @click="sendFeedback(message, false)"
                >
                  没帮助
                </button>
              </div>
              <section v-if="message.sources?.length" class="ask-sources">
                <h3>引用资料 <span class="hint">正文里的 [n] 可点回这里</span></h3>
                <details
                  v-for="(source, sourceIndex) in message.sources"
                  :id="citeId(sourceIndex + 1)"
                  :key="source.ref || sourceIndex"
                  class="ask-source-item"
                  :class="{ 'is-uncited': message.content && !isCited(message, sourceIndex) }"
                >
                  <summary>
                    <span class="badge">{{ sourceKindLabel(source.kind) }}</span>
                    <span class="ask-source-title">{{ source.title }}</span>
                    <span v-if="source.category" class="ask-source-category">{{ source.category }}</span>
                    <Icon name="chevronDown" :size="14" />
                  </summary>
                  <p class="ask-source-excerpt">{{ source.excerpt }}</p>
                  <a :href="sourceUrl(source)" class="text-link">打开原文</a>
                </details>
              </section>
            </template>
          </div>
        </div>

        <p v-else-if="loading" class="muted loading-line">正在检索资料并组织回答…</p>
        <EmptyState
          v-else
          icon="spark"
          title="还没有回答"
          description="选择服务商和回答模式，填写 Key 后提问。也可以先去关于页了解站点功能。"
        />
      </section>
    </div>
  </div>
</template>
