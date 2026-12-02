// 私信页的可单测纯逻辑抽离：vitest 环境是 node（无 jsdom，且计划约束不新增依赖），
// 消息合并判重、表情面板外点收起、轮询失败提示门控在此实现为纯函数/工厂，
// Messages.vue 只负责把它们接到 ref 与事件上。

// 会话消息合并：按 message.id 判重，只追加未见过的条目并按 id 升序。
// 轮询增量合并、WS 触发刷新与"加载更早"共用此函数，保证同一消息只渲染一条。
export function mergeMessagesById(existing, incoming) {
  const seen = new Set(existing.map((message) => message.id))
  const merged = [...existing]
  for (const message of incoming) {
    if (seen.has(message.id)) continue
    seen.add(message.id)
    merged.push(message)
  }
  merged.sort((a, b) => a.id - b.id)
  return merged
}

// 外点关闭处理器工厂：返回 document 级 click 处理器。面板未开时不响应；
// 点击目标落在 selector 包裹层（触发按钮 + 面板）内则忽略，避免自触发即关。
// target 用 closest 能力做鸭子类型判断，兼容非 Node 目标（视为外点）。
export function createClickOutsideHandler({ selector, isActive, close }) {
  return (event) => {
    if (!isActive()) return
    const target = event?.target
    if (target && typeof target.closest === 'function' && target.closest(selector)) return
    close()
  }
}

// 轮询失败提示门控：连续失败只放行第一次（onFailure 返回 true 表示该提示）；
// 成功后复位，下一轮新的故障再提示一次，避免每 10 秒刷屏 toast。
export function createFailureGate() {
  let failures = 0
  return {
    onFailure() {
      failures += 1
      return failures === 1
    },
    onSuccess() {
      failures = 0
    },
    get failures() {
      return failures
    }
  }
}

// 会话加载失败是否允许清屏：仅手动加载（首次/切人，auto=false）清空重开合理；
// 10 秒轮询或 WS 触发的刷新失败必须保留 peer/messages（审计高4）。
export function shouldResetThreadOnFailure(auto) {
  return auto !== true
}
