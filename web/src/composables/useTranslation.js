// 全站实时翻译 composable。复用站内 AI 流式通道（/api/ai/translate），
// 把正文按段落分块（每块 ≤ 2000 字，跳过代码块），并发上限 2 路，
// 译文缓存到 sessionStorage（key 含内容哈希 + 目标语言），避免重复请求。

const TEXT_LIMIT = 2000
const MAX_CONCURRENCY = 2
const LANGS = ['en', 'zh-CN', 'ja']
const KEY_PREFIX = 'folio.ai.key.'
const PROVIDER_STORAGE = 'folio.ai.provider'
const CACHE_PREFIX = 'folio.translate.'

// chunkText 把 Markdown 文本切成 ≤ limit 的块，尽量在段落边界切；
// 代码块（``` 包裹）视为整体保留、不拆开也不翻译（前端在渲染时跳过）。
// 返回 [{ text, translatable }]，translatable=false 的块原样保留。
export function chunkText(source, limit = TEXT_LIMIT) {
  const text = String(source || '')
  if (!text) return []
  const blocks = []
  const fenceRe = /```[\s\S]*?```/g
  let lastIndex = 0
  let match
  while ((match = fenceRe.exec(text)) !== null) {
    if (match.index > lastIndex) {
      blocks.push({ text: text.slice(lastIndex, match.index), translatable: true })
    }
    blocks.push({ text: match[0], translatable: false })
    lastIndex = fenceRe.lastIndex
  }
  if (lastIndex < text.length) {
    blocks.push({ text: text.slice(lastIndex), translatable: true })
  }

  // 可翻译块再按长度切，优先段落（\n\n）边界。
  const out = []
  for (const block of blocks) {
    if (!block.translatable) {
      out.push(block)
      continue
    }
    if (block.text.length <= limit) {
      out.push(block)
      continue
    }
    let rest = block.text
    while (rest.length > limit) {
      let cut = rest.lastIndexOf('\n\n', limit)
      if (cut < limit / 2) cut = rest.lastIndexOf('\n', limit)
      if (cut < limit / 2) cut = limit
      out.push({ text: rest.slice(0, cut), translatable: true })
      rest = rest.slice(cut)
    }
    if (rest) out.push({ text: rest, translatable: true })
  }
  return out
}

// hashText 生成稳定的短哈希（FNV-1a），用于缓存 key，避免把全文写进 key。
export function hashText(text) {
  let h = 0x811c9dc5
  for (let i = 0; i < text.length; i++) {
    h ^= text.charCodeAt(i)
    h = Math.imul(h, 0x01000193)
  }
  return (h >>> 0).toString(36)
}

export function cacheKey(text, lang) {
  return `${CACHE_PREFIX}${lang}.${hashText(text)}`
}

function readProvider() {
  try {
    return localStorage.getItem(PROVIDER_STORAGE) || ''
  } catch {
    return ''
  }
}

function readKey(provider) {
  if (!provider) return ''
  try {
    return sessionStorage.getItem(KEY_PREFIX + provider) || ''
  } catch {
    return ''
  }
}

// streamTranslate 请求单个块并流式拼接译文；onDelta 收到增量。
async function streamTranslate({ text, targetLang, provider, apiKey, model, signal, onDelta }) {
  const res = await fetch('/api/ai/translate', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Accept: 'text/event-stream' },
    credentials: 'same-origin',
    signal,
    body: JSON.stringify({ text, targetLang, provider, apiKey, model })
  })
  if (!res.ok) {
    let message = '翻译失败'
    try {
      const data = await res.json()
      message = data.error || message
    } catch {
      /* 非 JSON 错误体 */
    }
    throw new Error(message)
  }
  const reader = res.body?.getReader()
  if (!reader) throw new Error('当前浏览器不支持流式翻译')
  const decoder = new TextDecoder()
  let buffer = ''
  let full = ''
  while (true) {
    const { done, value } = await reader.read()
    if (done) break
    buffer += decoder.decode(value, { stream: true }).replace(/\r\n/g, '\n')
    let split = buffer.indexOf('\n\n')
    while (split >= 0) {
      const raw = buffer.slice(0, split)
      buffer = buffer.slice(split + 2)
      const parsed = parseSse(raw)
      if (parsed?.event === 'delta' && parsed.data?.text) {
        full += parsed.data.text
        onDelta?.(parsed.data.text)
      } else if (parsed?.event === 'done' && parsed.data?.text) {
        if (!full) full = parsed.data.text
      } else if (parsed?.event === 'error') {
        throw new Error(parsed.data?.error || '翻译失败')
      }
      split = buffer.indexOf('\n\n')
    }
  }
  return full
}

function parseSse(raw) {
  const lines = raw.split('\n')
  let event = 'message'
  const dataLines = []
  for (const line of lines) {
    if (line.startsWith('event:')) event = line.slice(6).trim()
    else if (line.startsWith('data:')) dataLines.push(line.slice(5).trim())
  }
  if (!dataLines.length) return null
  try {
    return { event, data: JSON.parse(dataLines.join('\n')) }
  } catch {
    return null
  }
}

// pool 以并发上限 MAX_CONCURRENCY 执行任务数组，保持结果顺序。
async function pool(tasks, limit) {
  const results = new Array(tasks.length)
  let next = 0
  async function worker() {
    while (next < tasks.length) {
      const i = next++
      results[i] = await tasks[i]()
    }
  }
  const workers = Array.from({ length: Math.min(limit, tasks.length) }, worker)
  await Promise.all(workers)
  return results
}

/**
 * createTranslator 返回 translate(source, targetLang) → Promise<译文全文>。
 * 依赖注入 fetch 相关配置，便于在组件里设置 abort。
 */
export function createTranslator({ signal, onProgress } = {}) {
  return async function translate(source, targetLang) {
    if (!LANGS.includes(targetLang)) throw new Error('不支持的目标语言')
    const key = cacheKey(source, targetLang)
    try {
      const cached = sessionStorage.getItem(key)
      if (cached) return cached
    } catch {
      /* sessionStorage 不可用则忽略缓存 */
    }
    const provider = readProvider()
    const apiKey = readKey(provider)
    // key 与 provider 由调用方在缺失时提示；这里只透传，后端会返回明确错误。

    const blocks = chunkText(source)
    const jobs = blocks.map((block, index) => async () => {
      if (!block.translatable) return block.text
      const text = await streamTranslate({
        text: block.text,
        targetLang,
        provider,
        apiKey,
        model: '',
        signal,
        onDelta: (delta) => onProgress?.(index, delta)
      })
      return text || block.text
    })
    const translated = await pool(jobs, MAX_CONCURRENCY)
    const joined = translated.join('')
    try {
      sessionStorage.setItem(key, joined)
    } catch {
      /* 配额满则跳过缓存 */
    }
    return joined
  }
}

export const TRANSLATE_LANGS = LANGS
