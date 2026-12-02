import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick, reactive, watch } from 'vue'
// 静态导入：新泄漏回归用例复用同一个模块实例，不依赖 vi.resetModules 每例重载，
// 由 __resetForTest 做用例隔离（对应审查指出的"跨组件引用计数泄漏覆盖不到"）。
import * as realtime from './useRealtime.js'

// 纯 node 环境下没有 window/WebSocket，用 EventTarget + 假 socket 驱动单例逻辑。
// CustomEvent 与 EventTarget 在 Node 19+ 已内建。

class FakeWebSocket {
  constructor(url) {
    this.url = url
    this.closed = false
    FakeWebSocket.instances.push(this)
  }
  close() {
    this.closed = true
  }
  fireOpen() {
    this.onopen?.()
  }
  fireMessage(data) {
    this.onmessage?.({ data: typeof data === 'string' ? data : JSON.stringify(data) })
  }
  fireClose() {
    this.onclose?.()
  }
}

let win

async function loadModule() {
  vi.resetModules()
  FakeWebSocket.instances = []
  win = new EventTarget()
  win.location = { protocol: 'http:', host: 'example.com' }
  win.setTimeout = (...args) => setTimeout(...args)
  win.clearTimeout = (...args) => clearTimeout(...args)
  globalThis.window = win
  globalThis.WebSocket = FakeWebSocket
  return await import('./useRealtime.js')
}

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
  delete globalThis.window
  delete globalThis.WebSocket
})

describe('nextReconnectDelay', () => {
  it('指数退避并封顶 30 秒', async () => {
    const { nextReconnectDelay } = await loadModule()
    expect(nextReconnectDelay(0)).toBe(1000)
    expect(nextReconnectDelay(1)).toBe(2000)
    expect(nextReconnectDelay(2)).toBe(4000)
    expect(nextReconnectDelay(3)).toBe(8000)
    expect(nextReconnectDelay(4)).toBe(16000)
    expect(nextReconnectDelay(5)).toBe(30000)
    expect(nextReconnectDelay(6)).toBe(30000)
    expect(nextReconnectDelay(-3)).toBe(1000)
  })
})

describe('connectRealtime 单连接', () => {
  it('多处 connect 幂等，共用一条 socket', async () => {
    const { connectRealtime, disconnectRealtime, realtimeConnected } = await loadModule()
    connectRealtime()
    connectRealtime()
    expect(FakeWebSocket.instances).toHaveLength(1)
    expect(FakeWebSocket.instances[0].url).toBe('ws://example.com/api/ws')

    // 引用计数未清零前，disconnect 不真正断开
    disconnectRealtime()
    expect(FakeWebSocket.instances[0].closed).toBe(false)
    disconnectRealtime()
    expect(FakeWebSocket.instances[0].closed).toBe(true)
    expect(realtimeConnected.value).toBe(false)
  })

  it('open/close 维护 realtimeConnected', async () => {
    const { connectRealtime, disconnectRealtime, realtimeConnected } = await loadModule()
    connectRealtime()
    const ws = FakeWebSocket.instances[0]
    ws.fireOpen()
    expect(realtimeConnected.value).toBe(true)
    ws.fireClose()
    expect(realtimeConnected.value).toBe(false)
    disconnectRealtime()
  })
})

describe('folio:ws 事件派发', () => {
  it('JSON 消息转发为 folio:ws 自定义事件，非 JSON 与无类型帧忽略', async () => {
    const { connectRealtime, disconnectRealtime } = await loadModule()
    const received = []
    win.addEventListener('folio:ws', (event) => received.push(event.detail))

    connectRealtime()
    const ws = FakeWebSocket.instances[0]
    ws.fireMessage({ type: 'notification', payload: { id: 7 } })
    ws.fireMessage('not-json{')
    ws.fireMessage({ noType: 1 })
    expect(received).toEqual([{ type: 'notification', payload: { id: 7 } }])
    disconnectRealtime()
  })

  it('ready 帧同样透传，由消费方自行过滤', async () => {
    const { connectRealtime, disconnectRealtime } = await loadModule()
    const received = []
    win.addEventListener('folio:ws', (event) => received.push(event.detail))
    connectRealtime()
    FakeWebSocket.instances[0].fireMessage({ type: 'ready', userID: 3 })
    expect(received).toEqual([{ type: 'ready', userID: 3 }])
    disconnectRealtime()
  })
})

describe('断线重连', () => {
  it('close 后按 1s 起步的退避重连，重连成功后计数归零', async () => {
    const { connectRealtime, disconnectRealtime } = await loadModule()
    connectRealtime()
    const first = FakeWebSocket.instances[0]
    first.fireOpen()
    first.fireClose()

    await vi.advanceTimersByTimeAsync(999)
    expect(FakeWebSocket.instances).toHaveLength(1)
    await vi.advanceTimersByTimeAsync(1)
    expect(FakeWebSocket.instances).toHaveLength(2)

    const second = FakeWebSocket.instances[1]
    second.fireOpen()
    second.fireClose()
    // 上一轮成功把 attempt 清零，这次仍是 1s
    await vi.advanceTimersByTimeAsync(1000)
    expect(FakeWebSocket.instances).toHaveLength(3)

    const third = FakeWebSocket.instances[2]
    third.fireClose()
    await vi.advanceTimersByTimeAsync(1000)
    expect(FakeWebSocket.instances).toHaveLength(3)
    await vi.advanceTimersByTimeAsync(1000)
    expect(FakeWebSocket.instances).toHaveLength(4)
    disconnectRealtime()
  })

  it('online 事件立即重连，不等退避计时器', async () => {
    const { connectRealtime, disconnectRealtime } = await loadModule()
    connectRealtime()
    FakeWebSocket.instances[0].fireClose()
    win.dispatchEvent(new Event('online'))
    expect(FakeWebSocket.instances).toHaveLength(2)
    // 补一次即时重连后，原退避不会叠加第二条连接
    await vi.advanceTimersByTimeAsync(30000)
    expect(FakeWebSocket.instances).toHaveLength(2)
    disconnectRealtime()
  })

  it('主动 disconnect 后不再重连', async () => {
    const { connectRealtime, disconnectRealtime } = await loadModule()
    connectRealtime()
    FakeWebSocket.instances[0].fireOpen()
    disconnectRealtime()
    await vi.advanceTimersByTimeAsync(60000)
    expect(FakeWebSocket.instances).toHaveLength(1)
    win.dispatchEvent(new Event('online'))
    expect(FakeWebSocket.instances).toHaveLength(1)
  })
})

// Fix round 1 回归：App.vue 的登录态同步必须严格边沿触发、connect/disconnect 成对。
// 旧实现监听 auth.user 对象本身（电平触发），refreshMe 重复赋新对象导致只 +1 不 -1，
// 登出后 socket 不摘回调、服务端回收会话后陷入 401 重连死循环。
describe('登录态边沿触发（跨组件引用计数泄漏回归）', () => {
  beforeEach(() => {
    FakeWebSocket.instances = []
    win = new EventTarget()
    win.location = { protocol: 'http:', host: 'example.com' }
    win.setTimeout = (...args) => setTimeout(...args)
    win.clearTimeout = (...args) => clearTimeout(...args)
    globalThis.window = win
    globalThis.WebSocket = FakeWebSocket
    realtime.__resetForTest()
  })

  it('refreshMe 重复赋值新 user 对象后登出：socket 关闭、计数归零、无重连悬挂', async () => {
    const auth = reactive({ user: null })
    const sync = realtime.createRealtimeLoginSync()
    const stop = watch(() => !!auth.user, sync)

    sync(Boolean(auth.user)) // 等价 App.vue onMounted 直调（此时未登录）
    expect(realtime.realtimeDebugState().refCount).toBe(0)

    auth.user = { id: 1 }
    await nextTick()
    expect(realtime.realtimeDebugState()).toMatchObject({ refCount: 1, hasSocket: true })

    // /me、/settings 保存等反复触发 refreshMe：每次都是新的相等对象，布尔边沿不变
    for (let i = 0; i < 4; i++) {
      auth.user = { id: 1, v: i }
      await nextTick()
      sync(Boolean(auth.user))
    }
    expect(realtime.realtimeDebugState().refCount).toBe(1)
    expect(FakeWebSocket.instances).toHaveLength(1)

    // 登出一次即应真正断开：引用归零、socket 关闭、无重连定时器
    auth.user = null
    await nextTick()
    const after = realtime.realtimeDebugState()
    expect(after).toMatchObject({ refCount: 0, hasSocket: false, hasPendingReconnect: false, connected: false })
    expect(FakeWebSocket.instances[0].closed).toBe(true)

    // 服务端回收会话触发的 close 不得再排重连（旧版正是这里开始无限撞 401）
    FakeWebSocket.instances[0].fireClose()
    await vi.advanceTimersByTimeAsync(120000)
    win.dispatchEvent(new Event('online'))
    expect(FakeWebSocket.instances).toHaveLength(1)

    // 登出后再卸载：sync(false) 幂等，引用计数不会减成负数
    sync(false)
    expect(realtime.realtimeDebugState().refCount).toBe(0)
    stop()
  })

  it('首屏竞态：守卫探活先于 watch 刷新、onMounted 直调在后，也只建立一次连接', async () => {
    const auth = reactive({ user: null })
    const sync = realtime.createRealtimeLoginSync()
    const stop = watch(() => !!auth.user, sync)

    auth.user = { id: 7 } // 守卫探活完成，watch 回调尚未 flush
    sync(Boolean(auth.user)) // onMounted 分支先执行
    await nextTick() // watch 的边沿回调随后到达

    expect(FakeWebSocket.instances).toHaveLength(1)
    expect(realtime.realtimeDebugState().refCount).toBe(1)

    sync(false) // 卸载
    expect(realtime.realtimeDebugState().refCount).toBe(0)
    expect(FakeWebSocket.instances[0].closed).toBe(true)
    stop()
  })
})
