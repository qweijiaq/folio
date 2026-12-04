// useWebVitals：把浏览器 PerformanceObserver / Resource Timing 聚合成性能面板要的几项。
// 口径分两层，不要混：
// - LCP / CLS 是 load 级指标，一次页面加载只有一组值，SPA 切路由无法重置，也不该伪造
//   「本路由的 LCP」——界面一律标「本次加载」。
// - 请求数是 Resource Timing 条目，可以按时间水位线切片：startTime 相对本次页面导航计时，
//   SPA 切页不会重新计时，所以监听路由变化（去掉 hash，锚点跳转不算切页），把切换那一刻的
//   performance.now() 记为水位线，之后的条目算「本次路由」，全量算「会话累计」。
// observer 仍然只注册一次（onMounted），路由切换只做快照重算，不新增 observer。
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import {
  accumulateShift,
  countByInitiator,
  countSince,
  normalizeResources,
  pickLcp,
  selectSince
} from '../utils/webVitals'

function now() {
  if (typeof performance !== 'undefined' && typeof performance.now === 'function') return performance.now()
  return Date.now()
}

export function useWebVitals() {
  const route = useRoute()

  const lcp = ref(null) // 毫秒
  const cls = ref(null)
  // 瀑布与「本次路由」请求数：只看水位线之后落地的条目。
  const routeResources = ref([])
  const routeRequestCount = ref(null)
  // 会话累计：本次页面加载至今的全部 resource 条目（原 requestCount 语义）。
  const sessionRequestCount = ref(null)
  const byInitiator = ref({})
  const supported = ref(false)
  const navigation = ref(null)
  // 水位线。初值 0 表示「本次路由即本次加载」——首屏那些 startTime 只有几毫秒的
  // 主包/样式必须算进本次路由；若初值取 setup 时的 performance.now()，最早期
  // 的条目会被判成「上一跳」而漏掉。
  const routeChangedAt = ref(0)

  let lcpObserver = null
  let shiftObserver = null
  let shiftState = { value: 0, lastAt: 0, windowStart: 0, sessionMax: 0 }
  let lcpEntry = null
  let refreshTimers = []
  // 首屏基线：vue-router 的初次解析（'/' → 真实路径）也会翻一次 route.fullPath，
  // 那不是用户点出来的切页。setup 时路由还没解析（matched 为空）说明下一次变化
  // 正是这次基线跳转——跳过它，水位线留在 0，首屏「本次路由」= 「会话累计」。
  // 若 setup 时路由已解析（命中后挂载），则首次变化就是真实切页，照常开表。
  let booted = route.matched.length > 0

  function clearRefreshTimers() {
    for (const id of refreshTimers) window.clearTimeout(id)
    refreshTimers = []
  }

  // 切页后的 chunk / 接口是陆续到达的，一次采样必然读到半截；补两次覆盖落地。
  function scheduleRefresh() {
    clearRefreshTimers()
    refreshTimers = [400, 1200].map((delay) => window.setTimeout(refreshResources, delay))
  }

  function refreshResources() {
    if (typeof performance === 'undefined' || typeof performance.getEntriesByType !== 'function') return
    const entries = performance.getEntriesByType('resource')
    // 会话累计要的是「条目数 + 分类计数」，条目本身只有瀑布用得上；
    // 瀑布吃的是 routeResources，所以这里不额外留一份全量条目。
    const sessionItems = normalizeResources(entries)
    sessionRequestCount.value = sessionItems.length
    routeResources.value = normalizeResources(selectSince(entries, routeChangedAt.value))
    routeRequestCount.value = countSince(entries, routeChangedAt.value)
    byInitiator.value = countByInitiator(sessionItems)
    const nav = performance.getEntriesByType('navigation')[0]
    if (nav) {
      navigation.value = {
        ttfb: Number(nav.responseStart) || 0,
        domContentLoaded: Number(nav.domContentLoadedEventEnd) || 0,
        load: Number(nav.loadEventEnd) || 0,
        transferSize: Number(nav.transferSize) || 0
      }
    }
  }

  // load 后补一次采样：Hero 图与首屏字体常常在 load 之后才落定。
  function onFirstLoad() {
    refreshResources()
  }

  onMounted(() => {
    if (typeof PerformanceObserver !== 'function') return
    supported.value = true

    try {
      lcpObserver = new PerformanceObserver((list) => {
        for (const entry of list.getEntries()) {
          lcpEntry = pickLcp(lcpEntry, entry)
        }
        if (lcpEntry) lcp.value = lcpEntry.time
      })
      lcpObserver.observe({ type: 'largest-contentful-paint', buffered: true })
    } catch {
      lcpObserver = null
    }

    try {
      shiftObserver = new PerformanceObserver((list) => {
        for (const entry of list.getEntries()) {
          shiftState = accumulateShift(shiftState, entry)
        }
        cls.value = shiftState.sessionMax || shiftState.value || 0
      })
      shiftObserver.observe({ type: 'layout-shift', buffered: true })
      // 支持 layout-shift 但本次没有偏移时也需要一个明确的 0，而不是一直显示「—」。
      cls.value = 0
    } catch {
      shiftObserver = null
    }

    refreshResources()
    // SPA 内导航时 load 早已触发，一次性监听不会再到；补两次采样覆盖资源陆续完成的情况。
    scheduleRefresh()
    window.addEventListener('load', onFirstLoad, { once: true })
  })

  // 路由变化只挪水位线并重算快照；observer 不重挂（会重复计数、也会漏掉旧条目）。
  // 用 fullPath 去掉 hash：锚点跳转（文章目录点一下）只是一次页内滚动，
  // 不该被当成「新路由」把请求数清零；query 保留，因为它通常伴随真实的数据请求。
  watch(
    () => route.fullPath.split('#')[0],
    () => {
      // 第一次变化是 vue-router 的初次解析，不是用户切页：跳过它，水位线留在 0。
      if (!booted) {
        booted = true
        return
      }
      routeChangedAt.value = now()
      refreshResources()
      scheduleRefresh()
    }
  )

  onBeforeUnmount(() => {
    lcpObserver?.disconnect()
    shiftObserver?.disconnect()
    clearRefreshTimers()
    window.removeEventListener('load', onFirstLoad)
  })

  return {
    lcp,
    cls,
    routeResources,
    routeRequestCount,
    sessionRequestCount,
    routeChangedAt,
    byInitiator,
    navigation,
    supported,
    refreshResources
  }
}
