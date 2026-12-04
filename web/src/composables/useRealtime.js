import { ref } from 'vue'

// App 级 WebSocket 单例：整站只维护一条到 /api/ws 的连接，凭据走 httpOnly Cookie
// （浏览器握手自动携带，不再经子协议或查询串传 token）。
// 收到的消息统一派发为 window 上的 folio:ws 自定义事件，各页面按需监听
// detail.type，不再各自建 socket。断线按指数退避重连（1s 起、封顶 30s），
// 网络恢复（online）立即重连；页面 hidden 不断连，活死连接由服务端心跳回收。

export const realtimeConnected = ref(false)

const BACKOFF_BASE_MS = 1000
const BACKOFF_CAP_MS = 30000

let socket = null
let refCount = 0
let reconnectTimer = null
let attempt = 0
let onlineBound = false

// 指数退避序列：1s, 2s, 4s, 8s, 16s, 30s, 30s…（纯函数，便于单测）。
export function nextReconnectDelay(count) {
  const n = Math.max(0, Number(count) || 0)
  return Math.min(BACKOFF_BASE_MS * 2 ** n, BACKOFF_CAP_MS)
}

// 把服务端事件转发到全局事件总线；未知/非 JSON 帧由调用方过滤后不会走到这里。
export function dispatchRealtimeEvent(data) {
  window.dispatchEvent(new CustomEvent('folio:ws', { detail: data }))
}

// 通过主连接发送一条 JSON 消息（如 presence.view）。未连接时静默丢弃：
// 共读状态是best-effort，不该因为 socket 没开就报错。
export function sendRealtime(payload) {
  if (!socket || socket.readyState !== 1) return false
  try {
    socket.send(JSON.stringify(payload))
    return true
  } catch {
    return false
  }
}

function realtimeURL() {
  const protocol = window.location.protocol === 'https:' ? 'wss' : 'ws'
  return `${protocol}://${window.location.host}/api/ws`
}

function clearReconnect() {
  if (reconnectTimer) {
    window.clearTimeout(reconnectTimer)
    reconnectTimer = null
  }
}

function scheduleReconnect() {
  if (reconnectTimer || refCount === 0) return
  const delay = nextReconnectDelay(attempt)
  attempt += 1
  reconnectTimer = window.setTimeout(() => {
    reconnectTimer = null
    openSocket()
  }, delay)
}

function openSocket() {
  if (socket || refCount === 0) return
  const ws = new WebSocket(realtimeURL())
  socket = ws
  ws.onopen = () => {
    realtimeConnected.value = true
    attempt = 0
  }
  ws.onmessage = (event) => {
    let data = null
    try {
      data = JSON.parse(event.data)
    } catch {
      return /* 忽略非 JSON 帧 */
    }
    if (data && typeof data.type === 'string') dispatchRealtimeEvent(data)
  }
  ws.onclose = () => {
    if (socket === ws) socket = null
    realtimeConnected.value = false
    scheduleReconnect()
  }
  // error 后必跟 close，重连统一交给 close 的退避逻辑。
  ws.onerror = () => {}
}

function onOnline() {
  if (refCount === 0 || socket) return
  attempt = 0
  clearReconnect()
  openSocket()
}

function bindOnline() {
  if (onlineBound) return
  onlineBound = true
  window.addEventListener('online', onOnline)
}

function unbindOnline() {
  if (!onlineBound) return
  onlineBound = false
  window.removeEventListener('online', onOnline)
}

// 模块级引用计数：多处 connect 幂等共用一条连接，最后一个 disconnect 才真正断开。
export function connectRealtime() {
  refCount += 1
  bindOnline()
  openSocket()
}

export function disconnectRealtime() {
  refCount = Math.max(0, refCount - 1)
  if (refCount > 0) return
  clearReconnect()
  unbindOnline()
  const ws = socket
  socket = null
  realtimeConnected.value = false
  if (ws) {
    // 摘掉 close 回调，主动断开不再触发重连。
    ws.onclose = null
    ws.onerror = null
    try {
      ws.close()
    } catch {
      /* 忽略断开异常 */
    }
  }
}

// 每个订阅登录态的调用方（如 App.vue）用它做连接生命周期配对：返回的同步函数幂等，
// 同一引用至多贡献一次 +1，登出/卸载时经它完成一次 -1。auth.user 被 refreshMe
// 重复赋成相等但不同引用的新对象时，只要布尔边沿不变就不会重复计数，
// 保证最后一个 disconnect 一定能把引用归零（否则登出后 socket 不断、401 重连无限循环）。
export function createRealtimeLoginSync() {
  let attached = false
  return function syncRealtime(loggedIn) {
    const should = Boolean(loggedIn)
    if (should === attached) return
    attached = should
    if (should) connectRealtime()
    else disconnectRealtime()
  }
}

// 只读的内部状态快照，供单测断言引用计数是否泄漏（不暴露可变引用）。
export function realtimeDebugState() {
  return {
    refCount,
    hasSocket: socket !== null,
    hasPendingReconnect: reconnectTimer !== null,
    onlineBound,
    attempt,
    connected: realtimeConnected.value
  }
}

// 复位模块级单例状态，供单测在同一模块实例上隔离用例（避免依赖 vi.resetModules 重载）。
export function __resetForTest() {
  clearReconnect()
  unbindOnline()
  const ws = socket
  socket = null
  refCount = 0
  attempt = 0
  realtimeConnected.value = false
  if (ws) {
    ws.onclose = null
    ws.onerror = null
    try {
      ws.close()
    } catch {
      /* 忽略断开异常 */
    }
  }
}
