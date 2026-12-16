// SSE 解析：把 /api/ai/ask/stream 的 `event:` / `data:` 文本块拆成结构化事件。
// 纯函数，便于单测；网络读取与状态更新留在调用方。

export function parseStreamEvent(raw) {
  if (!raw || !raw.trim()) return null
  let event = 'message'
  const dataLines = []
  for (const line of raw.split('\n')) {
    if (line.startsWith('event:')) event = line.slice(6).trim()
    else if (line.startsWith('data:')) dataLines.push(line.slice(5).trim())
  }
  if (!dataLines.length) return null
  try {
    return { event, payload: JSON.parse(dataLines.join('\n')) }
  } catch {
    return null
  }
}

// readEventStream 逐块读取 SSE 响应并派发事件。
export async function readEventStream(response, onEvent) {
  const reader = response.body?.getReader()
  if (!reader) throw new Error('当前浏览器不支持流式回答')
  const decoder = new TextDecoder()
  let buffer = ''
  // dispatch 解析单个 SSE 事件并回调。
  const dispatch = (raw) => {
    const parsed = parseStreamEvent(raw)
    if (parsed) onEvent(parsed.event, parsed.payload)
  }
  while (true) {
    const { done, value } = await reader.read()
    if (done) break
    buffer += decoder.decode(value, { stream: true }).replace(/\r\n/g, '\n')
    let split = buffer.indexOf('\n\n')
    while (split >= 0) {
      dispatch(buffer.slice(0, split))
      buffer = buffer.slice(split + 2)
      split = buffer.indexOf('\n\n')
    }
  }
  if (buffer.trim()) dispatch(buffer)
}
