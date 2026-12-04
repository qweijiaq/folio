import { onBeforeUnmount, onMounted, ref, unref } from 'vue'
import { sendRealtime } from './useRealtime'

// 共读状态：上报「我在读哪篇」，收听 presence.count 聚合人数。
// 显示规则（规格）：count>=2 → 「当前 N 人在读」；否则回退「最近 24 小时 N 人读过」（用传入的 fallbackCount）。
// 只显示聚合数字，不显示身份；WebSocket 未连接时静默回退。
export function presenceLabel(count, fallbackCount) {
  if (count >= 2) return `当前 ${count} 人在读`
  const recent = Number(fallbackCount) || 0
  if (recent > 0) return `最近 24 小时 ${recent} 人读过`
  return ''
}

// docId 可以是 ref 或返回 id 的函数（路由参数会变，每次心跳取最新值）。
function resolveId(docId) {
  const raw = typeof docId === 'function' ? docId() : unref(docId)
  return Number(raw) || 0
}

export function usePresence(docId, fallbackCount) {
  const count = ref(0)
  let heartbeat = null

  function view() {
    const id = resolveId(docId)
    if (id > 0) sendRealtime({ type: 'presence.view', docID: id })
  }

  function onEvent(event) {
    const data = event.detail || {}
    if (data.type !== 'presence.count') return
    if (Number(data.docID) === resolveId(docId)) count.value = Number(data.count) || 0
  }

  onMounted(() => {
    window.addEventListener('folio:ws', onEvent)
    view()
    // 每 15 秒重报一次心跳，保证服务端 TTL(45s) 内不掉线。
    heartbeat = window.setInterval(view, 15000)
  })

  onBeforeUnmount(() => {
    window.removeEventListener('folio:ws', onEvent)
    if (heartbeat) window.clearInterval(heartbeat)
    // 离开时告诉服务端我们不再读这篇。
    sendRealtime({ type: 'presence.view', docID: 0 })
  })

  return { count }
}
