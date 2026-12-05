export class ApiError extends Error {
  constructor(message, status = 0) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

// 会话令牌存在服务端下发的 httpOnly Cookie 里，前端不再接触 token；
// fetch 统一带 same-origin 凭据，401 通过 folio:unauthorized 事件收敛处理。
const DEFAULT_TIMEOUT = 20000
// 页面加载时常见多个请求同时撞 401（并发探活 + 列表），1 秒窗口内只派发一次，
// 避免重复弹 toast/跳转；下一个周期的失效会重新派发。
const UNAUTHORIZED_DEDUP_MS = 1000

let lastUnauthorizedDispatchAt = 0

export function handleUnauthorized() {
  const now = Date.now()
  if (now - lastUnauthorizedDispatchAt < UNAUTHORIZED_DEDUP_MS) return
  lastUnauthorizedDispatchAt = now
  window.dispatchEvent(new Event('folio:unauthorized'))
}

// 超时用内部 AbortController；外部 signal 优先走 AbortSignal.any，
// 环境不支持时手动转发 abort（组件卸载/竞态取消共用这条链路）。
function linkSignal(external, controller) {
  if (!external) return null
  if (external.aborted) {
    controller.abort(external.reason)
    return null
  }
  if (typeof AbortSignal.any === 'function') {
    try {
      return { combined: AbortSignal.any([external, controller.signal]), listener: null }
    } catch {
      /* 组合失败时退回手动转发 */
    }
  }
  const listener = () => controller.abort(external.reason)
  external.addEventListener('abort', listener, { once: true })
  return { combined: controller.signal, listener, source: external }
}

function abortError() {
  const err = new ApiError('请求已取消', 0)
  err.aborted = true
  return err
}

// 所有请求（含上传）的唯一内核：负责 fetch、超时/取消、错误解析与 401 收敛。
async function send(url, { method = 'GET', headers, body, signal, timeout = DEFAULT_TIMEOUT, fallback = '请求失败' }) {
  const controller = new AbortController()
  const link = linkSignal(signal, controller)
  let timedOut = false
  const timer = setTimeout(() => {
    timedOut = true
    controller.abort(new DOMException('request timeout', 'TimeoutError'))
  }, timeout)
  const fetchSignal = link?.combined || controller.signal

  let res
  try {
    res = await fetch(url, { method, headers, credentials: 'same-origin', body, signal: fetchSignal })
  } catch (err) {
    if (timedOut) throw new ApiError('请求超时，请重试', 0)
    if (signal?.aborted || err?.name === 'AbortError') throw abortError()
    throw new ApiError('网络连接失败，请确认服务已启动', 0)
  } finally {
    clearTimeout(timer)
    if (link?.listener) link.source.removeEventListener('abort', link.listener)
  }

  if (!res.ok) {
    let message = fallback
    try {
      const data = await res.json()
      message = data.error || data.message || message
    } catch {
      /* 非 JSON 错误体，用默认文案 */
    }
    if (res.status === 401) handleUnauthorized()
    throw new ApiError(message, res.status)
  }

  if (res.status === 204) return null
  const type = res.headers.get('content-type') || ''
  try {
    return type.includes('application/json') ? await res.json() : await res.text()
  } catch {
    if (timedOut) throw new ApiError('请求超时，请重试', 0)
    if (signal?.aborted) throw abortError()
    throw new ApiError('响应解析失败', 0)
  }
}

function buildUrl(path, query) {
  const url = new URL('/api' + path, window.location.origin)
  if (query) {
    Object.entries(query).forEach(([key, value]) => {
      if (value !== undefined && value !== null && value !== '') {
        url.searchParams.set(key, value)
      }
    })
  }
  return url
}

async function request(path, { method = 'GET', body, query, signal, timeout } = {}) {
  const options = { method, signal, fallback: '请求失败' }
  if (Number.isFinite(timeout)) options.timeout = timeout
  if (body !== undefined) {
    options.headers = { Accept: 'application/json', 'Content-Type': 'application/json' }
    options.body = JSON.stringify(body)
  } else {
    options.headers = { Accept: 'application/json' }
  }
  return send(buildUrl(path, query), options)
}

export const api = {
  get: (path, query, extra) => request(path, { query, ...extra }),
  post: (path, body, extra) => request(path, { method: 'POST', body, ...extra }),
  put: (path, body, extra) => request(path, { method: 'PUT', body, ...extra }),
  del: (path, extra) => request(path, { method: 'DELETE', ...extra }),
  uploadImage: (file, extra) => uploadFile('/api/images', file, '图片上传失败', 'image', extra),
  uploadAttachment: (file, extra) => uploadFile('/api/attachments', file, '附件上传失败', 'attachment', extra),
  // 媒体上传：multipart，assetType 必填，其余字段（title/tags/extra…）随文件一起提交。
  // 返回完整响应体（含 deduped），后台需要据此提示「已存在同一文件」。
  uploadMedia: (file, fields = {}) => uploadMultipart('/api/media', file, '媒体上传失败', fields),
  // 下载计数 +1 并拿回真实 fileURL，前台「下载原文件」先打这个接口。
  mediaDownload: (id) => request(`/media/${id}/download`, { method: 'POST', body: {} })
}

// uploadMultipart 与 uploadFile 同内核，额外把 fields 作为表单字段一起发。
async function uploadMultipart(endpoint, file, fallbackMessage, fields = {}) {
  const form = new FormData()
  form.append('file', file)
  Object.entries(fields).forEach(([key, value]) => {
    if (value === undefined || value === null || value === '') return
    form.append(key, typeof value === 'object' ? JSON.stringify(value) : String(value))
  })
  return send(new URL(endpoint, window.location.origin), {
    method: 'POST',
    headers: { Accept: 'application/json' },
    body: form,
    fallback: fallbackMessage,
    timeout: 180000
  })
}

// 上传走同一内核，只放宽默认超时（大文件 20 秒容易误伤）。
async function uploadFile(endpoint, file, fallbackMessage, key, extra = {}) {
  const form = new FormData()
  form.append('file', file)
  const options = {
    method: 'POST',
    headers: { Accept: 'application/json' },
    body: form,
    fallback: fallbackMessage,
    timeout: 120000,
    ...extra
  }
  const data = await send(new URL(endpoint, window.location.origin), options)
  return data?.[key]
}
