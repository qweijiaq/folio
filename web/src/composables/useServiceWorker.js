// Service Worker 注册：仅生产环境、window.load 之后注册，开发模式不注册（避免 HMR 被缓存）。
export function shouldRegisterServiceWorker(env = {}) {
  const isProd = env.PROD === true || env.MODE === 'production'
  const hasSW = typeof navigator !== 'undefined' && 'serviceWorker' in navigator
  // 自动化（Playwright）下不注册：SW 的缓存会干扰「首屏请求去重」等测试的确定性。
  const automated = typeof navigator !== 'undefined' && navigator.webdriver === true
  return isProd && hasSW && !automated
}

export function registerServiceWorker() {
  if (!shouldRegisterServiceWorker(import.meta.env)) return Promise.resolve(null)
  const register = () => {
    navigator.serviceWorker.register('/sw.js').catch(() => {
      /* 注册失败不影响站点 */
    })
  }
  // 动态 import 可能晚于 load 事件：已 complete 就立即注册，否则等 load。
  if (document.readyState === 'complete') register()
  else window.addEventListener('load', register, { once: true })
  return Promise.resolve(true)
}

// 清理离线缓存：设置面板提供入口。
export async function clearOfflineCaches() {
  if (typeof caches === 'undefined') return false
  const keys = await caches.keys()
  await Promise.all(keys.map((key) => caches.delete(key)))
  return true
}
