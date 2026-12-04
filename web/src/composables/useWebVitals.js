// useWebVitals：把浏览器 PerformanceObserver / Resource Timing 聚合成性能面板要的几项。
// 只观测当前这次页面加载，不做历史回放；observer 不可用时对应项保持 null（UI 显示「—」）。
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { accumulateShift, countByInitiator, normalizeResources, pickLcp } from '../utils/webVitals'

export function useWebVitals() {
  const lcp = ref(null) // 毫秒
  const cls = ref(null)
  const resources = ref([])
  const requestCount = ref(null)
  const byInitiator = ref({})
  const supported = ref(false)

  let lcpObserver = null
  let shiftObserver = null
  let shiftState = { value: 0, lastAt: 0, windowStart: 0, sessionMax: 0 }
  let lcpEntry = null
  const navigation = ref(null)

  function refreshResources() {
    if (typeof performance === 'undefined' || typeof performance.getEntriesByType !== 'function') return
    const entries = performance.getEntriesByType('resource')
    resources.value = normalizeResources(entries)
    requestCount.value = resources.value.length
    byInitiator.value = countByInitiator(resources.value)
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
    window.setTimeout(refreshResources, 1200)
    window.addEventListener('load', refreshResources, { once: true })
  })

  onBeforeUnmount(() => {
    lcpObserver?.disconnect()
    shiftObserver?.disconnect()
    window.removeEventListener('load', refreshResources)
  })

  return { lcp, cls, resources, requestCount, byInitiator, navigation, supported, refreshResources }
}
