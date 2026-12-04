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

// 浏览器地址栏那条路径 = 首屏真正要落地的路由。vue-router 的初次解析会把它推给
// useRoute（'/' → '/articles'），但那不是用户切页，靠它跟初始解析区分开。
function locationPath() {
  if (typeof window === 'undefined' || !window.location) return null
  return normalizePath(window.location.pathname || '/')
}

function normalizePath(path) {
  const value = String(path || '/').split('#')[0].split('?')[0]
  return value.replace(/\/+$/, '') || '/'
}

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
  // 水位线只在「path 变了」时才推动。首屏不靠 watch 开表（落地 '/' 时初次解析
  // 不翻 fullPath，watch 一个都不触发；拿「首次变化」当闸门正好把用户第一次点开
  // 的页面吞掉），所以 onMounted 里就把水位线钉在 0：首屏「本次路由」= 全会话条目，
  // 文案显示「本次加载」。query 变化（Search 逐键 push query）只重新采样、不动水位线，
  // 否则每敲一个字符「本次路由」就清零一次。
  let lastPath = route.path
  // 挂载时路由还没解析（matched 为空且地址栏已指向别的路径）说明下一次变化正是
  // vue-router 的初次解析，不是用户切页：认下它，水位线仍留在 0。
  // 直接落地 '/' 时地址栏与 route.path 一致，不做豁免，首跳照常开表。
  let awaitingInitial = route.matched.length === 0 && locationPath() !== route.path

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
    // 首屏基线显式钉在 0：不等 watch。落地 '/' 时 vue-router 的初次解析 path 不变、
    // watch 一次都不触发，若把开表交给「第一次变化」，用户点开的第一个页面会被
    // 当成基线吞掉（本次路由 0）。这里直接定基线 = 全会话条目。
    routeChangedAt.value = 0
    lastPath = route.path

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
  // 不该被当成「新路由」把请求数清零。
  // 只有 path 变了才推水位线；query 变了（Search 逐键 push query）只重新采样。
  watch(
    () => route.fullPath.split('#')[0],
    () => {
      const path = route.path
      // 挂载时路由未解析 → 这一次变化正是 vue-router 的初次解析，不是用户切页。
      if (awaitingInitial) {
        awaitingInitial = false
        lastPath = path
        return
      }
      if (path === lastPath) {
        // 同 path 只换了 query：数据会重新请求，但水位线不动，免得计数清零。
        refreshResources()
        scheduleRefresh()
        return
      }
      lastPath = path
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
