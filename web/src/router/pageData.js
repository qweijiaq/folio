import { ref } from 'vue'
import { buildTree, flattenTree } from '../utils/tree'
import { auth } from '../stores/auth'
import { searchContent } from '../api/search'
import { api } from '../api/client'
import { LIST_PAGE_SIZE } from '../views/admin/shared'
import { SEARCHABLE_KINDS } from '../utils/kinds'

export const articlePageSize = 9
export const profilePageSize = 12
export const searchPageSize = 12
export const waitingForPage = ref(false)

// 按导航实例传递一次结果。即使路径相同，后退、重访、切换账号也不复用旧正文。
const prepared = new WeakMap()
let pending

function fetchPage(route, signal) {
  const get = (path, query) => api.get(path, query, { signal })
  const { query, params } = route
  switch (route.name) {
    case 'home':
      return Promise.allSettled([
        get('/docs', { kind: 'article', sort: 'home', page: 1, pageSize: 5 }),
        get('/docs', { kind: 'doc', page: 1, pageSize: 6 }),
        get('/projects')
      ])
    case 'articles':
      return get('/docs', {
        kind: 'article', page: Number(query.page) || 1, pageSize: articlePageSize,
        tag: query.tag || undefined, categoryID: query.category || undefined
      })
    case 'docs':
      return get('/doc-tree')
    case 'doc': {
      // 从知识库入口跳转时沿用同一次导航的目录，不重复请求或跨账号缓存。
      const source = route.redirectedFrom
      const tree = source?.name === 'docs' && prepared.get(source.meta)?.value
      if (tree) prepared.delete(source.meta)
      return Promise.all([get('/docs/' + encodeURIComponent(params.id)), tree || get('/doc-tree')])
    }
    case 'article':
      return get('/docs/' + encodeURIComponent(params.id))
    case 'series':
      return get('/series')
    case 'series-detail':
      return get('/series/' + encodeURIComponent(params.id))
    case 'profile':
      return Promise.all([
        get('/users/' + encodeURIComponent(params.username)),
        get('/docs', { author: params.username, kind: 'article', page: 1, pageSize: profilePageSize })
      ])
    case 'search': {
      const q = String(query.q || '').trim()
      const tag = String(query.tag || '').trim()
      if (!q && !tag) return
      return Promise.allSettled([
        searchContent({ q, tag, kind: 'all', page: Number(query.page) || 1, pageSize: searchPageSize }, signal),
        q ? get('/search/all', { q, resources: 1, group: 'all', page: 1 }) : null
      ])
    }
    case 'admin':
      if (!query.tab || query.tab === 'content') {
        return get('/admin/docs', {
          page: 1, pageSize: LIST_PAGE_SIZE, mine: query.mine === '1' ? '1' : undefined,
          kind: SEARCHABLE_KINDS.includes(query.kind) ? query.kind : undefined
        })
      }
  }
}

export function cancelPageLoad() {
  pending?.abort()
  pending = null
  waitingForPage.value = false
}

function lastDocKey() {
  return 'folio:last-doc:' + (auth.user?.id ?? 'guest')
}

export function rememberDoc(id) {
  try {
    localStorage.setItem(lastDocKey(), String(id))
  } catch { /* 禁用本地存储时仍可读写文档。 */ }
}

// 只有当前账号可见的目录项才能成为入口。已删除、收回权限的旧记录自动失效。
function libraryTarget(to, tree) {
  let last
  try {
    last = localStorage.getItem(lastDocKey())
  } catch { /* 首次打开或存储不可用时按目录顺序阅读。 */ }
  const docs = flattenTree(buildTree(tree.items))
  const doc = docs.find(item => String(item.id) === last) || docs[0]
  if (doc) return { name: 'doc', params: { id: doc.id }, query: to.query, hash: to.hash }
}

// 知识库入口先确定具体地址，直达其他页面仍由页面自己的加载态和首页直出处理。
export async function preparePage(to, from) {
  if (to.name !== 'docs' && (!from.name || to.path === from.path)) return
  const controller = new AbortController()
  const request = fetchPage(to, controller.signal)
  if (!request) return
  pending = controller
  const timer = setTimeout(() => {
    if (pending === controller) waitingForPage.value = true
  }, 180)
  try {
    const value = await request
    if (controller.signal.aborted) return false
    prepared.set(to.meta, { value })
    if (to.name === 'docs') return libraryTarget(to, value)
  } catch (error) {
    // 由目标页原有的 403、404 和重试界面处理，避免重复 GET。
    if (!controller.signal.aborted) prepared.set(to.meta, { error })
  } finally {
    clearTimeout(timer)
    if (pending === controller) {
      pending = null
      waitingForPage.value = false
    }
  }
}

export async function pageData(route, signal) {
  const entry = prepared.get(route.meta)
  if (!entry) return fetchPage(route, signal)
  prepared.delete(route.meta)
  if (entry.error) throw entry.error
  return entry.value
}

// 搜索结果与资源分组有独立的刷新与错误处理，首屏合并等待后分别消费。
export function takeSearchResults(route) {
  const entry = prepared.get(route.meta)
  prepared.delete(route.meta)
  const results = entry?.value
  return (index, fallback) => {
    const result = results?.[index]
    if (!result) return fallback()
    results[index] = null
    if (result.status === 'rejected') throw result.reason
    return result.value
  }
}
