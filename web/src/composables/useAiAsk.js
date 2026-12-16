import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import { toast } from '../stores/toast'
import { citeId, citedNumbers, sourceUrl } from '../utils/citations'
import { parseStreamEvent, readEventStream } from '../utils/aiStream'

const KEY_PREFIX = 'folio.ai.key.'
const PROVIDER_STORAGE = 'folio.ai.provider'
const CUSTOM_MODEL = '__custom__'
const SOURCE_KIND_LABELS = {
  help: '站点帮助',
  doc: '文档'
}

const examples = [
  '这个站点怎么发布一篇文章？',
  '邀请注册和公开注册有什么区别？',
  '如何关闭私信和评论通知？',
  '站点的七牛云存储怎么配置？'
]

// safeGet 安全读取本地存储，异常时返回空值。
function safeGet(storage, key) {
  try {
    return storage.getItem(key) || ''
  } catch {
    return ''
  }
}

// safeSet 安全写入本地存储。
function safeSet(storage, key, value) {
  try {
    storage.setItem(key, value)
  } catch {
    /* 隐私模式下可能不可用，不影响本次提问 */
  }
}

// safeRemove 安全删除本地存储项。
function safeRemove(storage, key) {
  try {
    storage.removeItem(key)
  } catch {
    /* ignore */
  }
}

// 问 AI 页的状态机：服务商/Key/模型选择、知识库元信息、SSE 对话流。
// 页面只保留渲染，这里集中管理请求与持久化，避免单文件继续膨胀。
export function useAiAsk() {
  const route = useRoute()
  const router = useRouter()

  const aiMeta = ref(null)
  const savedKeys = ref({})
  const rememberKey = ref(false)
  const providerId = ref('')
  const apiKey = ref('')
  const model = ref('')
  const customModel = ref('')
  const question = ref(String(route.query.q || '').slice(0, 500))
  const thread = ref([])
  const contextDoc = ref(null)
  const loading = ref(false)
  const loadingStage = ref('')
  const providersLoading = ref(true)
  const providersError = ref('')
  const error = ref('')
  const threadEl = ref(null)
  let abortController = null

  const providers = ref([])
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

  // readKey 读取当前服务商在本机保存的密钥。
  function readKey(id) {
    return safeGet(sessionStorage, KEY_PREFIX + id)
  }

  // storeKey 保存当前服务商的密钥。
  function storeKey(id, value) {
    if (!id) return
    const trimmed = (value || '').trim()
    if (trimmed) safeSet(sessionStorage, KEY_PREFIX + id, trimmed)
    else safeRemove(sessionStorage, KEY_PREFIX + id)
  }

  // providerName 返回服务商的展示名称。
  function providerName(id) {
    return providers.value.find((item) => item.id === id)?.name || id
  }

  // sourceKindLabel 返回引用来源类型的展示文案。
  function sourceKindLabel(kind) {
    return SOURCE_KIND_LABELS[kind] || '文章'
  }

  // 回答里被 [n] 引用到的编号：证据列表据此把未被引用的条目弱化。
  // 同一条回答的每个来源都会调用 isCited，按内容缓存 Set，流式追加时内容变化自动失效。
  const citedCache = new WeakMap()
  function citedOf(message) {
    const content = message?.content || ''
    const cached = message ? citedCache.get(message) : null
    if (cached && cached.content === content) return cached.numbers
    const numbers = new Set(citedNumbers(content))
    if (message) citedCache.set(message, { content, numbers })
    return numbers
  }

  // isCited 判断来源是否被当前回答引用。
  function isCited(message, index) {
    return citedOf(message).has(index + 1)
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

  // resetForProvider 切换服务商时重置模型与密钥状态。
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
    safeSet(localStorage, PROVIDER_STORAGE, id)
  }

  // fetchModels 拉取当前服务商的可用模型列表。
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

  // onProviderChange 切换服务商并加载对应配置。
  function onProviderChange(id) {
    storeKey(providerId.value, apiKey.value)
    error.value = ''
    resetForProvider(id)
  }

  // loadProviders 加载服务商与知识库信息。
  async function loadProviders() {
    try {
      const data = await api.get('/ai/providers')
      providers.value = data.providers || []
      if (!providers.value.length) {
        providersError.value = '暂时没有可用的 AI 服务商'
        return
      }
      const preferred = safeGet(localStorage, PROVIDER_STORAGE)
      const initial = providers.value.find((item) => item.id === preferred) || providers.value[0]
      resetForProvider(initial.id)
    } catch (err) {
      providersError.value = err.message || '加载 AI 服务商失败'
    } finally {
      providersLoading.value = false
    }
  }

  // loadContextDoc 加载指定文档作为问答上下文。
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

  // clearContext 清除已选上下文文档。
  function clearContext() {
    contextDoc.value = null
    const query = { ...route.query }
    delete query.doc
    router.replace({ name: 'ask', query })
  }

  // loadMeta 加载问答页的元信息与示例问题。
  async function loadMeta() {
    try {
      aiMeta.value = await api.get('/ai/meta')
    } catch {
      /* 知识库信息加载失败不影响提问 */
    }
  }

  // loadSavedKeys 读取已保存的服务商密钥状态。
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

  // useExample 使用示例问题填充输入框。
  function useExample(text) {
    question.value = text
    nextTick(() => document.querySelector('#ask-question')?.focus())
  }

  // clearKey 清除当前服务商保存的密钥。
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

  // buildHistory 构造发送给模型的对话历史。
  function buildHistory() {
    return thread.value
      .filter((item) => (item.role === 'user' || item.role === 'assistant') && !item.pending && item.content?.trim())
      .slice(-6)
      .map((item) => ({ role: item.role, content: item.content }))
  }

  // 流式跟随：只有用户本来就贴在底部时才自动滚（否则中途回看会被不断拽回）。
  const stickyToBottom = ref(true)

  // updateSticky 更新提问栏的吸顶状态。
  function updateSticky() {
    const el = threadEl.value
    if (!el) return
    // 距底部 80px 内都算「在看最新内容」。
    stickyToBottom.value = el.scrollHeight - el.scrollTop - el.clientHeight < 80
  }

  // scrollThread 将对话滚动到底部。
  async function scrollThread() {
    await nextTick()
    const el = threadEl.value
    if (el && stickyToBottom.value) el.scrollTop = el.scrollHeight
  }

  // applyStreamEvent 将流式事件合并到当前回答。
  function applyStreamEvent(event, payload, assistant) {
    if (event === 'meta') {
      assistant.sources = payload.sources || []
      assistant.provider = payload.provider || assistant.provider
      assistant.model = payload.model || assistant.model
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

  // readStream 读取 SSE 流并逐事件回调。
  async function readStream(response, assistant) {
    await readEventStream(response, (event, payload) => {
      applyStreamEvent(event, payload, assistant)
    })
  }

  // ask 发送问题并流式接收回答。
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
      retrieved: 0,
      pending: true,
      truncated: false,
      error: '',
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
          mode: 'strict',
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

  // stopAsk 中止当前流式请求。
  function stopAsk() {
    if (abortController) abortController.abort()
  }

  // clearThread 清空当前对话并重置状态。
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

  return {
    CUSTOM_MODEL,
    examples,
    providers,
    aiMeta,
    savedKeys,
    rememberKey,
    providerId,
    apiKey,
    model,
    customModel,
    question,
    thread,
    contextDoc,
    loading,
    loadingStage,
    providersLoading,
    providersError,
    error,
    threadEl,
    currentProvider,
    isLocalProvider,
    providerOptions,
    modelSelectOptions,
    knowledge,
    hasSavedKey,
    fetchingModels,
    fetchError,
    fetchNote,
    providerName,
    sourceKindLabel,
    citeId,
    sourceUrl,
    isCited,
    onAnswerClick,
    fetchModels,
    onProviderChange,
    clearContext,
    useExample,
    clearKey,
    updateSticky,
    ask,
    stopAsk,
    clearThread
  }
}
