import { createRouter, createWebHistory } from 'vue-router'
import { auth, loggedIn, refreshMe } from '../stores/auth'
import { toast } from '../stores/toast'
import { cancelPageLoad, preparePage } from './pageData'
import Home from '../views/Home.vue'

const routes = [
  { path: '/', name: 'home', component: Home, meta: { title: '首页' } },
  { path: '/articles', name: 'articles', component: () => import('../views/Articles.vue'), meta: { title: '文章' } },
  { path: '/articles/:id', name: 'article', component: () => import('../views/ArticleDetail.vue'), meta: { title: '文章' } },
  { path: '/series', name: 'series', component: () => import('../views/SeriesList.vue'), meta: { title: '合集' } },
  { path: '/series/:id', name: 'series-detail', component: () => import('../views/SeriesDetail.vue'), meta: { title: '合集' } },
  { path: '/projects', redirect: '/#projects' },
  { path: '/faq/:id(\\d+)?', redirect: to => to.params.id ? '/docs/' + to.params.id : '/docs' },
  { path: '/docs', name: 'docs', component: () => import('../views/Docs.vue'), meta: { title: '知识库' } },
  { path: '/docs/:id', name: 'doc', component: () => import('../views/DocDetail.vue'), meta: { title: '文档' } },
  // 旧书签只转到仍在使用的栏目，不把私人查询参数传入目标页。
  { path: '/collections/:id?', redirect: { path: '/series', query: {}, hash: '' } },
  { path: '/media/:type?', redirect: { path: '/', query: {}, hash: '' } },
  { path: '/:legacy(reading|reports)', redirect: { path: '/articles', query: {}, hash: '' } },
  { path: '/:legacy(trajectory|watch|links|changelog|questions|shouts)', redirect: { path: '/', query: {}, hash: '' } },
  { path: '/search', name: 'search', component: () => import('../views/Search.vue'), meta: { title: '搜索' } },
  { path: '/u/:username', name: 'profile', component: () => import('../views/Profile.vue'), meta: { title: '主页' } },
  { path: '/login', name: 'login', component: () => import('../views/Login.vue'), meta: { title: '登录', guest: true } },
  { path: '/register', name: 'register', component: () => import('../views/Register.vue'), meta: { title: '注册', guest: true } },
  { path: '/forgot', name: 'forgot', component: () => import('../views/Forgot.vue'), meta: { title: '找回密码', guest: true } },
  {
    path: '/write/:id?',
    name: 'write',
    component: () => import('../views/Write.vue'),
    meta: { title: '写作', auth: true, staff: true }
  },
  { path: '/publish', redirect: { name: 'write', query: { import: '1' } } },
  { path: '/messages', name: 'messages', component: () => import('../views/Messages.vue'), meta: { title: '消息', auth: true } },
  { path: '/ask', redirect: to => ({ name: 'ask', query: to.query }) },
  { path: '/search/ask', name: 'ask', component: () => import('../views/Ask.vue'), meta: { title: '问 AI', auth: true } },
  { path: '/me', name: 'me', component: () => import('../views/Me.vue'), meta: { title: '我的', auth: true } },
  {
    path: '/admin',
    name: 'admin',
    component: () => import('../views/Admin.vue'),
    meta: { title: '管理后台', auth: true, staff: true }
  },
  { path: '/:pathMatch(.*)*', name: 'notfound', component: () => import('../views/NotFound.vue'), meta: { title: '未找到' } }
]

// 内容异步挂载时，等页面足够高再恢复历史位置。用户主动滚动或再次导航即取消。
let cancelRestore
// 历史位置等页面高度，章节链接等目标元素；二者共用取消和超时清理。
function waitForPosition(locate, fallback, byId = false) {
  const current = locate()
  if (current) return current
  return new Promise((resolve) => {
    const events = ['wheel', 'touchstart', 'pointerdown', 'keydown']
    const Observer = byId ? MutationObserver : ResizeObserver
    const observer = new Observer(() => {
      const position = locate()
      if (position) finish(position)
    })
    // cancel 取消滚动位置恢复并清理监听。
    const cancel = () => finish(false)
    // finish 结束等待并清理监听与定时器。
    function finish(position) {
      observer.disconnect()
      clearTimeout(timer)
      events.forEach(type => window.removeEventListener(type, cancel))
      cancelRestore = null
      resolve(position)
    }
    cancelRestore = cancel
    const timer = setTimeout(() => finish(fallback), 1800)
    events.forEach(type => window.addEventListener(type, cancel, { passive: true }))
    if (byId) observer.observe(document.body, { childList: true, subtree: true })
    else observer.observe(document.body)
  })
}

// 在已滚动的正文中切换目录项，让吸顶目录留在原位，同时让新标题可见。
const sidebarTop = new WeakMap()
const router = createRouter({
  history: createWebHistory(),
  routes,
  // scrollBehavior 控制路由切换后的滚动位置与平滑行为。
  scrollBehavior(to, from, saved) {
    const listTop = to.name === 'articles' && from.name === 'article' && window.history.state?.articleListTop
    if (saved || Number.isFinite(listTop)) {
      const position = { top: saved?.top ?? listTop }
      return waitForPosition(() => document.documentElement.scrollHeight >= position.top + window.innerHeight && position, position)
    }
    if (to.name === 'articles' && from.name === 'articles' && to.query.page !== from.query.page) return { top: 0 }
    if (to.hash) {
      const reduce = window.matchMedia('(prefers-reduced-motion: reduce)').matches
      return waitForPosition(() => {
        const target = document.getElementById(to.hash.slice(1))
        if (!target) return null
        for (let el = target.parentElement; el; el = el.parentElement) {
          if (el.matches('.md-fold-body[hidden]')) {
            el.hidden = false
            el.previousElementSibling.setAttribute('aria-expanded', 'true')
          }
        }
        return { el: target.closest('h1,h2,h3,h4') || target, top: 96, behavior: reduce || !from.name ? 'auto' : 'smooth' }
      }, false, true)
    }
    if (sidebarTop.has(to.meta)) {
      const layout = document.querySelector('.docs-layout--toc')
      if (layout) return { top: Math.max(0, window.scrollY + layout.getBoundingClientRect().top - sidebarTop.get(to.meta)) }
    }
    return to.path === from.path ? false : { top: 0 }
  }
})

const STAFF_ROLES = ['super_admin', 'admin']

router.beforeEach(async (to) => {
  cancelPageLoad()
  cancelRestore?.()
  if (to.name === 'admin' && to.query.tab === 'access') {
    return { name: 'admin', query: { tab: 'users', dialog: 'access' }, replace: true }
  }
  if (to.name === 'articles') {
    const q = String(to.query.q || '').trim()
    const author = String(to.query.author || '').trim()
    if (q) return { name: 'search', query: { q } }
    if (author) return { name: 'profile', params: { username: author } }
  }
  // 登录状态由服务端会话（httpOnly Cookie）驱动，首屏导航先探活一次再判断。
  if (!auth.ready) {
    // 探活完成前先把目标路由的异步 chunk 拉起来，两个请求并行而不是串行等待。
    for (const record of to.matched) {
      for (const loader of Object.values(record.components || {})) {
        if (typeof loader === 'function') {
          try {
            Promise.resolve(loader()).catch(() => {})
          } catch {
            /* 预取失败交给路由自身的加载流程报错 */
          }
        }
      }
    }
    await refreshMe()
  }
  if (to.name === 'me' && ['articles', 'docs'].includes(to.query.tab)) {
    const kind = to.query.tab === 'docs' ? 'doc' : 'article'
    return { name: 'admin', query: { tab: 'content', kind, mine: '1' }, replace: true }
  }
  if (to.meta.guest && loggedIn()) {
    return { path: '/' }
  }
  if (!to.meta.auth && !to.meta.staff) return true
  if (!loggedIn()) {
    return { path: '/login', query: { redirect: to.fullPath } }
  }
  let user = auth.user
  if (to.meta.staff) {
    user = await refreshMe()
  }
  if (!user) {
    return { path: '/login', query: { redirect: to.fullPath } }
  }
  if (to.meta.staff && !STAFF_ROLES.includes(user.role)) {
    toast(to.name === 'admin' ? '需要管理员权限' : '只有管理员可以发布内容')
    return { path: '/' }
  }
  return true
})

router.beforeResolve(async (to, from) => {
  const target = await preparePage(to, from)
  if (target !== undefined) return target
  // 只在连续阅读文章时传递列表上下文，分享地址保持干净。
  if (to.name === 'article') {
    if (from.name === 'articles') {
      to.meta.articleList = { name: 'articles', query: from.query, state: { articleListTop: window.scrollY } }
    } else if (from.name === 'article') {
      to.meta.articleList = from.meta.articleList
    }
  }
  if (to.name === 'doc' && from.name === 'doc' && to.path !== from.path && window.scrollY > 0) {
    const side = document.querySelector('.docs-side')
    if (side && getComputedStyle(side).position === 'sticky') {
      sidebarTop.set(to.meta, Math.max(parseFloat(getComputedStyle(side).top) || 0, side.getBoundingClientRect().top))
    }
  }
})

router.afterEach((to) => {
  document.title = 'FOLIO'
})

export default router
