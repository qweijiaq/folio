// Folio 离线阅读 Service Worker。默认拒绝，只有显式白名单的公开 GET 才缓存。
// 隐私红线：/api/me、/api/messages、/api/ai、/api/admin、/api/auth 等一律不进缓存。
const VERSION = 'folio-v7'
const STATIC_CACHE = `${VERSION}-static`
const PAGE_CACHE = `${VERSION}-pages`
const API_CACHE = `${VERSION}-api`

const STATIC_PREFIXES = ['/assets/', '/theme-boot.js', '/folio-mark-v2.svg', '/favicon.ico', '/apple-touch-icon.png', '/manifest.webmanifest']
const PUBLIC_API_PREFIXES = ['/api/docs', '/api/site', '/api/doc-tree', '/api/art/']
const DENY_PREFIXES = ['/api/me', '/api/messages', '/api/inbox', '/api/notifications', '/api/notices', '/api/ai', '/api/admin', '/api/ws', '/api/auth']

function isStatic(pathname) {
  return STATIC_PREFIXES.some((p) => pathname.startsWith(p))
}
function isPublicApi(pathname) {
  return PUBLIC_API_PREFIXES.some((p) => pathname.startsWith(p))
}
function isDenied(pathname) {
  return DENY_PREFIXES.some((p) => pathname.startsWith(p))
}

self.addEventListener('install', (event) => {
  self.skipWaiting()
})

self.addEventListener('activate', (event) => {
  event.waitUntil(
    (async () => {
      // 清理旧版本缓存。
      const keys = await caches.keys()
      await Promise.all(keys.filter((k) => k.startsWith('folio-v') && !k.startsWith(VERSION + '-')).map((k) => caches.delete(k)))
      // 保留离线页面依赖的构建资源，仅刷新未带内容指纹的外观资源。
      const assets = await caches.open(STATIC_CACHE)
      const appearance = ['/favicon.svg', ...STATIC_PREFIXES.filter(path => !path.endsWith('/'))]
      await Promise.all(appearance.map(path => assets.delete(path, { ignoreSearch: true })))
      await self.clients.claim()
    })()
  )
})

self.addEventListener('fetch', (event) => {
  const request = event.request
  if (request.method !== 'GET') return
  const url = new URL(request.url)
  if (url.origin !== self.location.origin) return
  if (isDenied(url.pathname)) return
  // 带凭据的请求不进缓存（静态资源除外，它们是公开且无状态）。
  const hasAuth = request.headers.get('authorization') || request.headers.get('cookie')
  if (hasAuth && !isStatic(url.pathname)) return

  if (isStatic(url.pathname)) {
    event.respondWith(cacheFirst(request, STATIC_CACHE))
    return
  }
  if (isPublicApi(url.pathname)) {
    event.respondWith(staleWhileRevalidate(request, API_CACHE))
    return
  }
  // 页面导航：network-first，失败回退缓存的首页/该页。
  if (request.mode === 'navigate') {
    event.respondWith(networkFirstPage(request))
  }
})

async function cacheFirst(request, cacheName) {
  const cache = await caches.open(cacheName)
  const cached = await cache.match(request)
  if (cached) return cached
  const response = await fetch(request)
  if (response && response.ok) cache.put(request, response.clone())
  return response
}

async function staleWhileRevalidate(request, cacheName) {
  const cache = await caches.open(cacheName)
  const cached = await cache.match(request)
  const network = fetch(request)
    .then((response) => {
      // 只缓存 2xx 公开响应；401/403 等错误态不写。
      if (response && response.ok) cache.put(request, response.clone())
      return response
    })
    .catch(() => cached)
  // 头条切换后站内返回首页应与直达一致，只有离线时才回退缓存。
  if (new URL(request.url).searchParams.get('sort') === 'home') return (await network) || Response.error()
  return cached || network
}

async function networkFirstPage(request) {
  const cache = await caches.open(PAGE_CACHE)
  try {
    const response = await fetch(request)
    if (response && response.ok) cache.put(request, response.clone())
    return response
  } catch {
    const cached = await cache.match(request)
    if (cached) return cached
    const home = await cache.match('/')
    if (home) return home
    return new Response('离线且没有缓存这一页。', { status: 503, headers: { 'Content-Type': 'text/plain; charset=utf-8' } })
  }
}
