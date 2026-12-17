import { onMounted, onBeforeUnmount, ref, shallowRef } from 'vue'
import { toast } from '../stores/toast'

// 写作页懒加载期间也不能绕过草稿保护。
export const prepareEditorRefresh = shallowRef(null)

export function useVersionCheck(route) {
  const available = ref(false)
  let entry, timer, controller, latest, deferred
  let retryAt = 0
  let lastCheck = 0

  async function check() {
    if (!entry || controller || document.hidden || !navigator.onLine) return
    controller = new AbortController()
    lastCheck = Date.now()
    const timeout = setTimeout(() => controller?.abort(), 10000)
    try {
      const response = await fetch('/version.json', { cache: 'no-store', signal: controller.signal })
      if (!response.ok) return
      const data = await response.json()
      if (!/^\/assets\/index-[\w-]+\.js$/.test(data?.entry)) return
      latest = data.entry
      available.value = latest !== entry && (latest !== deferred || Date.now() >= retryAt)
    } catch {
      // 离线、超时或部署切换期间，下次再检查。
    } finally {
      clearTimeout(timeout)
      controller = null
    }
  }

  function resume() {
    if (Date.now() - lastCheck >= 60000) check()
  }

  onMounted(() => {
    entry = document.querySelector('script[type="module"][src^="/assets/index-"]')?.getAttribute('src')
    if (!entry) return
    check()
    timer = setInterval(check, 5 * 60000)
    document.addEventListener('visibilitychange', resume)
    window.addEventListener('focus', resume)
    window.addEventListener('online', check)
    window.addEventListener('vite:preloadError', check)
  })
  onBeforeUnmount(() => {
    clearInterval(timer)
    controller?.abort()
    document.removeEventListener('visibilitychange', resume)
    window.removeEventListener('focus', resume)
    window.removeEventListener('online', check)
    window.removeEventListener('vite:preloadError', check)
  })

  function later() {
    deferred = latest
    retryAt = Date.now() + 30 * 60000
    available.value = false
  }

  function refresh() {
    if (!navigator.onLine) return toast('网络已断开，请联网后再刷新')
    if (route.name === 'write' && !prepareEditorRefresh.value) return toast('编辑器正在加载，请稍后再试')
    if (prepareEditorRefresh.value && !prepareEditorRefresh.value()) return
    window.location.reload()
  }

  return { available, later, refresh }
}
