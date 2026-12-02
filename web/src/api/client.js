export class ApiError extends Error {
  constructor(message, status = 0) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

// 会话令牌存在服务端下发的 httpOnly Cookie 里，前端不再接触 token；
// fetch 统一带 same-origin 凭据，401 通过 folio:unauthorized 事件收敛处理。
async function request(path, { method = 'GET', body, query } = {}) {
  const url = new URL('/api' + path, window.location.origin)
  if (query) {
    Object.entries(query).forEach(([key, value]) => {
      if (value !== undefined && value !== null && value !== '') {
        url.searchParams.set(key, value)
      }
    })
  }
  const headers = { Accept: 'application/json' }
  if (body !== undefined) headers['Content-Type'] = 'application/json'

  let res
  try {
    res = await fetch(url, {
      method,
      headers,
      credentials: 'same-origin',
      body: body === undefined ? undefined : JSON.stringify(body)
    })
  } catch {
    throw new ApiError('网络连接失败，请确认服务已启动', 0)
  }

  if (!res.ok) {
    let message = '请求失败'
    try {
      const data = await res.json()
      message = data.error || data.message || message
    } catch {
      /* ignore */
    }
    if (res.status === 401) {
      window.dispatchEvent(new Event('folio:unauthorized'))
    }
    throw new ApiError(message, res.status)
  }

  if (res.status === 204) return null
  const type = res.headers.get('content-type') || ''
  return type.includes('application/json') ? res.json() : res.text()
}

export const api = {
  get: (path, query) => request(path, { query }),
  post: (path, body) => request(path, { method: 'POST', body }),
  put: (path, body) => request(path, { method: 'PUT', body }),
  del: (path) => request(path, { method: 'DELETE' }),
  uploadImage: (file) => uploadImage(file),
  uploadAttachment: (file) => uploadAttachment(file)
}

async function uploadImage(file) {
  return uploadFile('/api/images', file, '图片上传失败', 'image')
}

async function uploadAttachment(file) {
  return uploadFile('/api/attachments', file, '附件上传失败', 'attachment')
}

async function uploadFile(endpoint, file, fallbackMessage, key) {
  const form = new FormData()
  form.append('file', file)
  const headers = { Accept: 'application/json' }

  let res
  try {
    res = await fetch(endpoint, { method: 'POST', headers, credentials: 'same-origin', body: form })
  } catch {
    throw new ApiError(`${fallbackMessage}，请检查网络`, 0)
  }
  if (!res.ok) {
    let message = fallbackMessage
    try {
      const data = await res.json()
      message = data.error || message
    } catch {
      /* ignore */
    }
    if (res.status === 401) {
      window.dispatchEvent(new Event('folio:unauthorized'))
    }
    throw new ApiError(message, res.status)
  }
  const data = await res.json()
  return data[key]
}
