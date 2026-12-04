// 性能面板的数据层：只用浏览器原生 PerformanceObserver / PerformanceResourceTiming，
// 不引任何依赖。纯计算部分单独导出，node 环境可测；浏览器 API 缺失时一律给 null，
// UI 显示「—」而不是 0——隐私模式下 observer 静默失效，0 会被误读成「完美」。

// CLS 口径：只累加「非用户输入触发」的 layout-shift（hadRecentInput 的抖动是用户
// 自己滚动/点击造成的，不该算布局不稳）。input 是评分表返回的累计值。
export function accumulateShift(state, entry) {
  if (!entry || entry.hadRecentInput) {
    return { value: state.value, lastAt: state.lastAt }
  }
  const start = Number(entry.startTime) || 0
  const gap = start - (Number(state.lastAt) || 0)
  // 会话窗口：相邻偏移间隔 >1s 或窗口总长 >5s 时重新开窗（Web Vitals 官方口径）。
  const inWindow = gap < 1000 && start - (Number(state.windowStart) || start) < 5000
  const next = inWindow ? state.value + (Number(entry.value) || 0) : Number(entry.value) || 0
  return {
    value: next,
    lastAt: start,
    windowStart: inWindow ? Number(state.windowStart) || start : start,
    sessionMax: Math.max(Number(state.sessionMax) || 0, next)
  }
}

// LCP 是「最大内容绘制」里最后报到的那个（浏览器会持续更新）。
export function pickLcp(current, entry) {
  const size = Number(entry?.size) || 0
  if (!entry) return current
  if (current === null || size >= (Number(current.size) || 0)) {
    return { time: Number(entry.startTime) || 0, size }
  }
  return current
}

const INITIATOR_TONE = {
  script: 'script',
  css: 'css',
  link: 'css',
  xmlhttprequest: 'xhr',
  fetch: 'fetch',
  img: 'img',
  image: 'img'
}

// 资源瀑布：按 startTime 排序、时长归一化到 0–1、剥掉查询串（可能带 token）。
export function normalizeResources(entries) {
  const list = Array.isArray(entries) ? entries : []
  const items = list
    .filter((entry) => entry && entry.name)
    .map((entry) => {
      const name = stripQuery(String(entry.name))
      const startTime = Number(entry.startTime) || 0
      const duration = Number(entry.duration) || 0
      const ttfb = Math.max(0, (Number(entry.responseStart) || 0) - (Number(entry.startTime) || 0))
      return {
        name,
        shortName: shortName(name),
        initiatorType: String(entry.initiatorType || 'other'),
        tone: INITIATOR_TONE[entry.initiatorType] || 'other',
        startTime,
        duration,
        ttfb,
        transferSize: Number(entry.transferSize) || 0
      }
    })
    .sort((a, b) => a.startTime - b.startTime)
  const maxDuration = items.reduce((max, item) => Math.max(max, item.startTime + item.duration), 0)
  return items.map((item) => ({
    ...item,
    end: item.startTime + item.duration,
    // 相对整段瀑布长度归一，便于横条按比例画出。
    offsetRatio: maxDuration > 0 ? item.startTime / maxDuration : 0,
    widthRatio: maxDuration > 0 ? Math.min(1, item.duration / maxDuration) : 0
  }))
}

function stripQuery(name) {
  const index = name.indexOf('?')
  return index === -1 ? name : name.slice(0, index)
}

function shortName(name) {
  try {
    const url = new URL(name, 'http://local')
    const path = url.pathname
    return path.length > 34 ? `…${path.slice(-33)}` : path
  } catch {
    return name.length > 34 ? `…${name.slice(-33)}` : name
  }
}

// 资源条目按 initiator 统计，供 HUD 的「请求数」。
export function countByInitiator(items) {
  const counts = {}
  for (const item of Array.isArray(items) ? items : []) {
    counts[item.initiatorType] = (counts[item.initiatorType] || 0) + 1
  }
  return counts
}

// 「本次路由」口径：Resource Timing 的 startTime 是相对本次页面导航的毫秒数，
// SPA 切页不会重新计时，所以用 watch 触发时的 performance.now() 当水位线，
// startTime >= since 的条目才算这一跳产生的。恰好等于 since 的计入——同一毫秒
// 落地的请求属于哪一边都有争议，趋势上归「新」更贴近「切页后有没有发请求」。
export function selectSince(entries, since) {
  const list = Array.isArray(entries) ? entries : []
  const floor = Number(since) || 0
  return list.filter((entry) => (Number(entry?.startTime) || 0) >= floor)
}

export function countSince(entries, since) {
  return selectSince(entries, since).length
}
