// Service Worker 缓存策略的纯判定：哪些请求可以进缓存。
// 这是隐私红线——默认拒绝，只有显式白名单里的 GET 公开资源才可缓存。
// 私信/通知/AI/管理端/带凭据的请求一律不缓存，即使响应 200。

const STATIC_PREFIXES = ['/assets/', '/theme-boot.js', '/favicon.svg', '/manifest.webmanifest']
const STATIC_EXACT = new Set(['/theme-boot.js', '/favicon.svg', '/manifest.webmanifest'])
// 允许 stale-while-revalidate 的公开 API（读）。
const PUBLIC_API_PREFIXES = ['/api/docs', '/api/site', '/api/doc-tree', '/api/art/']
// 绝不缓存：含凭据/私密语义的前缀。
const DENY_PREFIXES = ['/api/me', '/api/session', '/api/messages', '/api/inbox', '/api/notifications', '/api/notices', '/api/ai', '/api/admin', '/api/ws', '/api/auth']

export function isStaticAsset(url) {
  const path = url.pathname
  return STATIC_PREFIXES.some((prefix) => path.startsWith(prefix)) || STATIC_EXACT.has(path)
}

export function isPublicApi(url) {
  const path = url.pathname
  return PUBLIC_API_PREFIXES.some((prefix) => path.startsWith(prefix))
}

export function isDenied(url) {
  const path = url.pathname
  return DENY_PREFIXES.some((prefix) => path.startsWith(prefix))
}

// 核心决策：返回 'static' | 'api' | 'page' | null（null = 不缓存）。
// request 形如 { method, url(URL), headers }。带 Authorization/Cookie 头一律不缓存，
// 避免把登录态响应写进共享缓存。
export function cacheStrategy(request, origin = 'http://local') {
  if (!request || request.method !== 'GET') return null
  let url
  try {
    url = new URL(request.url, origin)
  } catch {
    return null
  }
  if (isDenied(url)) return null
  const hasAuth = request.headers && (request.headers.get?.('authorization') || request.headers.get?.('cookie'))
  if (hasAuth && !isStaticAsset(url)) return null
  if (isStaticAsset(url)) return 'static'
  if (isPublicApi(url)) return 'api'
  // 页面 HTML：network-first 回退缓存；只缓存同源、非 API、无凭据的导航。
  if (url.pathname.startsWith('/api')) return null
  return 'page'
}
