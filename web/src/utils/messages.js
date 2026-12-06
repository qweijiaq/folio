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

// 是否为「手动加载」会话（首次/切人，auto=false）：仅手动加载失败才清空重开（审计高4）；
// 10 秒轮询或 WS 触发的刷新失败必须保留 peer/messages，连续故障只弹首次提示。
export function isManualLoad(auto) {
  return auto !== true
}

// ---------------- 通知类型分支 ----------------
// 审核结果通知（留言/勘误/提问/策展）与评论通知语义完全不同：它没有 actor 行为，
// content 就是完整文案（如「你的留言已通过审核」），不能套评论模板渲染成「X 评论了你」。

export function isModerationNotification(item) {
  return item?.type === 'moderation'
}

// 通知的跳转目标。审核通知：staff 去后台审核队列；作者侧服务端只下发文案，
// 没有回指字段（见报告 B1 接口缺口），因此返回空串表示「不可跳转」。
export function notificationTarget(item, { staff = false } = {}) {
  if (!item) return ''
  if (isModerationNotification(item)) return staff ? '/admin?tab=moderation' : ''
  if (item.type === 'access_request') return '/admin?tab=requests'
  if (item.type === 'access_result') {
    return item.docID ? `/docs/${item.docID}` : ''
  }
  if (!item.docID) return item.actor?.username ? `/u/${item.actor.username}` : ''
  return `/${item.docKind === 'doc' ? 'docs' : 'articles'}/${item.docID}`
}

// 通知正文旁的动作描述。审核通知直接用服务端内容（含「已驳回（理由）」），
// 其余类型按 actor 行为生成。
export function notificationText(item) {
  if (!item) return ''
  if (isModerationNotification(item)) return String(item.content || '你的内容审核状态已更新')
  if (item.type === 'follow') return '关注了你'
  if (item.type === 'mention') return '在评论中提到了你'
  if (item.type === 'access_request') return '申请阅读你的私密文档'
  if (item.type === 'access_result') return '处理了你的私密阅读申请'
  if (item.type === 'like') return `赞了你的${item.docKind === 'doc' ? '文档' : '文章'}`
  return `评论了你的${item.docKind === 'doc' ? '文档' : '文章'}`
}

// 通知图标：审核结果用勾选，避免落到默认的「评论气泡」。
export function notificationIcon(item) {
  if (!item) return 'comment'
  if (isModerationNotification(item)) return 'check'
  if (item.type.startsWith('access')) return 'lock'
  if (item.type === 'follow') return 'follow'
  if (item.type === 'mention') return 'message'
  if (item.type === 'like') return 'heart'
  return 'comment'
}
