<script setup>
import { waitingForPage } from './router/pageData'
import { computed, defineAsyncComponent, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { auth, logout, logoutLocal, refreshInbox, refreshMe } from './stores/auth'
import { createRealtimeLoginSync } from './composables/useRealtime'
import { loadSite, site } from './stores/site'
import { applyTheme, currentThemeLabel, toggleTheme, ui } from './stores/ui'
import { lockBodyScroll, unlockBodyScroll } from './composables/useModal'
import { toast } from './stores/toast'
import Icon from './components/Icon.vue'
import UserAvatar from './components/UserAvatar.vue'
import ToastHost from './components/ToastHost.vue'
// 跨路由共享基线（按钮/表单/面板/文章头部/me 骨架等）；页面专属样式随路由 chunk 懒加载
import './styles/pages/global.css'
import { confirmState } from './stores/confirm'

// 四个全局浮层都在首次触发时才需要：按需拉取 chunk，并从入口包里挪走。
const CommandPalette = defineAsyncComponent(() => import('./components/CommandPalette.vue'))
const ConfirmHost = defineAsyncComponent(() => import('./components/ConfirmHost.vue'))

const router = useRouter()
const route = useRoute()
const menuOpen = ref(false)
const mobileOpen = ref(false)
const scrolled = ref(false)
const showBackTop = ref(false)
const mobileViewport = ref(false)
const reader = computed(() => route.name === 'article' || route.name === 'doc')
const headerTop = computed(() => mobileViewport.value && reader.value)
// 首次打开后保持挂载：浮层的关闭动画与焦点归还依赖组件仍活着。
const paletteReady = ref(false)
const confirmReady = ref(false)
watch(() => ui.searchOpen, (open) => { if (open) paletteReady.value = true })
watch(() => confirmState.open, (open) => { if (open) confirmReady.value = true })
let inboxTimer = null

const unreadTotal = computed(() => (auth.unread.messages || 0) + (auth.unread.notifications || 0))
const staff = computed(() => ['super_admin', 'admin'].includes(auth.user?.role))
// 导航、预加载与站点图标共用公开地址，避免开发环境内联旧版图片。
const brandMark = '/folio-mark-v2.svg'
const primaryNav = [
  { label: '文章', to: '/articles' },
  { label: '知识库', to: '/docs' },
]
const userTrigger = ref(null)
const mobileTrigger = ref(null)
const today = new Date().getFullYear()

// doLogout 调用登出并返回首页。
async function doLogout() {
  await logout()
  menuOpen.value = false
  mobileOpen.value = false
  toast('已退出登录')
  router.push('/')
}

// onDocumentClick 处理全局点击，点击外部时关闭用户菜单。
function onDocumentClick(event) {
  if (!event.target.closest('.user-menu')) menuOpen.value = false
}

// onScroll 根据滚动位置更新页面滚动状态。
function onScroll() {
  scrolled.value = window.scrollY > 8
  showBackTop.value = window.scrollY > 600
}

// backToTop 平滑滚动回页面顶部。
function backToTop() {
  window.scrollTo({ top: 0, behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' })
}

// openSearch 打开全局搜索面板。
function openSearch() {
  // 菜单与浮层不能叠着：浮层关掉后不该看到后面还开着的移动菜单。
  mobileOpen.value = false
  ui.searchOpen = true
}

// onNavClick 处理移动端导航点击并收起菜单。
function onNavClick(path) {
  if (route.path === path || (path === '/docs' && route.name === 'doc')) backToTop()
}

// 高亮口径：前缀匹配（/docs/123 归到知识库），但只认整段路径边界，
function isNavActive(to) {
  if (to === '/articles' && ['series', 'series-detail'].includes(route.name)) return true
  if (route.path === to || route.path.startsWith(`${to}/`)) return true
  return false
}

// onKeydown 处理全局键盘快捷键。
function onKeydown(event) {
  const tag = (event.target.tagName || '').toLowerCase()
  const typing = tag === 'input' || tag === 'textarea' || tag === 'select' || event.target.isContentEditable
  if ((event.key === '/' && !typing) || ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k')) {
    event.preventDefault()
    mobileOpen.value = false
    ui.searchOpen = true
  }
  if (event.key === 'Escape') {
    if (mobileOpen.value) mobileTrigger.value?.focus()
    // searchOpen 的 Esc 关闭移交 CommandPalette 的 useModal（浮层栈栈顶语义），
    // 此处不再无条件清 searchOpen，避免灯箱等上层浮层可见时 Esc 误关下层面板。
    if (menuOpen.value) userTrigger.value?.focus()
    mobileOpen.value = false
    menuOpen.value = false
  }
}

// onUnauthorized 在会话失效时清理本地用户状态。
function onUnauthorized() {
  // 未登录时的 401（比如首屏探活）不打扰用户；只有登录态失效才提示并跳登录。
  if (!auth.user) return
  logoutLocal()
  toast('登录状态已失效，请重新登录', 'error')
  if (route.path !== '/login') {
    router.push({ path: '/login', query: { redirect: route.fullPath } })
  }
}

// onRealtimeEvent 根据实时事件刷新未读角标与站点状态。
function onRealtimeEvent(event) {
  // App 只管未读角标：收到服务端推送的任何 inbox 相关事件就刷一次计数。
  // 私信内容的渲染归 Messages 页自己监听处理，避免双份逻辑。
  const data = event.detail || {}
  if (data.type === 'notification' || data.type === 'message') {
    refreshInbox()
  }
}

// 单条 App 级 WS 连接随登录态起落（未登录时握手只会 401，不必空转重试）。
// 注意 watch 源必须是 `!!auth.user` 的布尔边沿：refreshMe 每次成功都会给
// auth.user 赋一个新的相等对象，若直接监听对象本身会被电平触发反复 +1，
// 登出时只 -1 一次 → socket 不断开、401 重连无限循环。syncRealtime 自身
// 幂等，watch 分支与 onMounted 直调（首屏守卫先探活完成）合计也只 +1。
const syncRealtime = createRealtimeLoginSync()
watch(
  () => !!auth.user,
  syncRealtime
)

watch(
  () => route.fullPath,
  () => {
    menuOpen.value = false
    mobileOpen.value = false
    ui.searchOpen = false
    refreshInbox()
  }
)

// 移动菜单打开时锁住 body：菜单自身在 .mobile-nav 内滚动（限高到视口减吸顶栏），
// 页面若跟着滚，header 会被顶出屏幕、关闭按钮也就跟着没了。
// 卸载兜底必须还原，否则路由切换走掉的实例会把页面永久锁死。
watch(mobileOpen, (open) => (open ? lockBodyScroll() : unlockBodyScroll()))

// 菜单开着时转横屏 / 拉宽窗口：>900px 收起 .mobile-nav（base.css 的断点），
// 菜单从 DOM 上消失但 mobileOpen 仍是 true，body 锁就再也没人释放——页面卡死不能滚。
// 命中宽屏断点时把 mobileOpen 置回 false，解锁由上面的 watch 自然完成。
// 初始 matches 不处理（桌面端本就无法打开移动菜单），只响应跨断点变化。
let wideViewport = null
// onWideViewport 根据视口宽度切换桌面与移动导航状态。
function onWideViewport(event) {
  mobileViewport.value = !event.matches
  if (event.matches) mobileOpen.value = false
}

onMounted(() => {
  applyTheme()
  loadSite()
  if (!auth.ready) refreshMe()
  onScroll()
  window.addEventListener('scroll', onScroll, { passive: true })
  window.addEventListener('keydown', onKeydown)
  window.addEventListener('folio:unauthorized', onUnauthorized)
  window.addEventListener('folio:ws', onRealtimeEvent)
  document.addEventListener('click', onDocumentClick)
  // 断点监听：900px 是 .mobile-nav / .mobile-toggle 的唯一切换点（见 base.css）。
  // 用 901px 的 min-width 表达「>900」，与 CSS 的 max-width: 900px 严格互补，不留窄带空档。
  if (window.matchMedia) {
    wideViewport = window.matchMedia('(min-width: 901px)')
    mobileViewport.value = !wideViewport.matches
    if (wideViewport.addEventListener) wideViewport.addEventListener('change', onWideViewport)
    else if (wideViewport.addListener) wideViewport.addListener(onWideViewport) // 老 Safari
  }
  syncRealtime(Boolean(auth.user))
  // WS 是主通道，这里的固定轮询只做兜底（断线窗口内角标最多滞后 60s）；
  // 页面不可见时跳过，回到前台先由路由切换触发刷新。
  inboxTimer = window.setInterval(() => {
    if (document.visibilityState === 'hidden') return
    refreshInbox()
  }, 60000)
})

onBeforeUnmount(() => {
  window.removeEventListener('scroll', onScroll)
  window.removeEventListener('keydown', onKeydown)
  window.removeEventListener('folio:unauthorized', onUnauthorized)
  window.removeEventListener('folio:ws', onRealtimeEvent)
  document.removeEventListener('click', onDocumentClick)
  if (wideViewport) {
    if (wideViewport.removeEventListener) wideViewport.removeEventListener('change', onWideViewport)
    else if (wideViewport.removeListener) wideViewport.removeListener(onWideViewport)
    wideViewport = null
  }
  // 菜单还开着就卸载（整站热切换/路由重建）：把 body 的锁还回去。
  if (mobileOpen.value) unlockBodyScroll()
  if (inboxTimer) window.clearInterval(inboxTimer)
  syncRealtime(false)
})
</script>

<template>
  <div class="app-shell">
    <a class="skip-link" href="#main">跳到正文</a>
    <div class="print-watermark" aria-hidden="true">
      <strong>{{ site.name }} · 原创</strong>
      <span>{{ site.owner.name }} · {{ today }}</span>
    </div>
    <header class="site-header" :class="{ 'is-scrolled': scrolled }">
      <div class="container header-inner">
        <RouterLink to="/" class="brand" aria-label="FOLIO 首页">
          <img class="brand-mark" :src="brandMark" width="32" height="32" alt="" />
          <span class="brand-name">FOLIO</span>
        </RouterLink>

        <Transition name="back-top">
          <button v-if="showBackTop && headerTop" class="icon-btn reader-top" type="button" aria-label="回到顶部" @click="backToTop">
            <Icon name="arrowUp" :size="18" />
          </button>
        </Transition>
        <nav class="primary-nav" aria-label="主导航">
          <template v-for="item in primaryNav" :key="item.label">
            <RouterLink
              :to="item.to"
              class="nav-link"
              :class="{ 'is-active': isNavActive(item.to) }"
              @click="onNavClick(item.to)"
            >
              {{ item.label }}
            </RouterLink>
          </template>
        </nav>

        <div class="header-actions">
          <span id="article-toc-slot"></span>
          <button class="icon-btn" type="button" aria-label="搜索" title="搜索（/ 或 ⌘K）" @click="openSearch">
            <Icon name="search" :size="19" />
          </button>
          <button
            class="icon-btn theme-toggle"
            type="button"
            :aria-label="`切换黑白主题（当前${currentThemeLabel()}）`"
            :title="`主题：${currentThemeLabel()}（点击切换）`"
            @click="toggleTheme"
          >
            <Icon :name="ui.theme === 'dark' ? 'sun' : 'moon'" :size="18" />
          </button>
          <RouterLink v-if="auth.user" to="/messages" class="icon-btn badge-holder" aria-label="消息" title="消息">
            <Icon name="message" :size="19" />
            <span v-if="unreadTotal" class="nav-badge">{{ unreadTotal > 9 ? '9+' : unreadTotal }}</span>
          </RouterLink>
          <div v-if="auth.user" class="user-menu">
            <button ref="userTrigger" :aria-expanded="menuOpen" class="avatar-button" type="button" aria-label="用户菜单" @click.stop="mobileOpen = false; menuOpen = !menuOpen">
              <UserAvatar eager :username="auth.user.username" :nickname="auth.user.nickname" :size="32" />
            </button>
            <Transition name="dropdown">
              <div v-if="menuOpen" class="user-dropdown">
                <div class="dropdown-head">
                  <strong>{{ auth.user.nickname }}</strong>
                  <span>@{{ auth.user.username }}</span>
                </div>
                <RouterLink v-if="staff" to="/admin" class="dropdown-item">
                  <Icon name="settings" :size="16" /> 管理后台
                </RouterLink>
                <RouterLink to="/me" class="dropdown-item">
                  <Icon name="user" :size="16" /> 个人空间
                </RouterLink>
                <RouterLink v-if="staff" to="/write" class="dropdown-item">
                  <Icon name="edit" :size="16" /> 写作
                </RouterLink>
                <button class="dropdown-item dropdown-item--danger" type="button" @click="doLogout">
                  <Icon name="logout" :size="16" /> 退出登录
                </button>
              </div>
            </Transition>
          </div>
          <RouterLink v-else-if="auth.ready" class="nav-login" :to="{ path: '/login', query: { redirect: route.fullPath } }">登录</RouterLink>
          <span v-else class="account-slot" aria-hidden="true"></span>

          <button class="icon-btn mobile-toggle" type="button" aria-label="菜单" :aria-expanded="mobileOpen" aria-controls="mobile-menu" ref="mobileTrigger" @click.stop="menuOpen = false; mobileOpen = !mobileOpen">
            <Icon :name="mobileOpen ? 'close' : 'menu'" :size="21" />
          </button>
        </div>
      </div>

      <Transition name="search-slide">
        <nav v-if="mobileOpen" id="mobile-menu" class="mobile-nav" aria-label="移动端导航">
          <div class="container">
            <button class="mobile-link mobile-link--button" type="button" @click="openSearch">
              <Icon name="search" :size="16" />
              搜索
            </button>
            <RouterLink
              v-for="item in primaryNav"
              :key="item.to"
              :to="item.to"
              class="mobile-link"
              :class="{ 'is-active': isNavActive(item.to) }"
            >
              {{ item.label }}
            </RouterLink>
            <RouterLink v-if="auth.user" to="/me" class="mobile-link">我的</RouterLink>
            <RouterLink v-else-if="auth.ready" :to="{ path: '/login', query: { redirect: route.fullPath } }" class="mobile-link">登录</RouterLink>
          </div>
        </nav>
      </Transition>
    </header>

    <div v-if="waitingForPage" class="navigation-status" role="status">正在打开…</div>
    <main id="main" class="site-main" :aria-busy="waitingForPage || undefined">
      <!-- 路由模块加载完再原位替换，正文与固定定位控件不参与整页淡出或位移。 -->
      <RouterView v-slot="{ Component, route: current }">
        <component :is="Component" :key="current.name === 'doc' ? 'doc' : current.path" />
      </RouterView>
    </main>

    <!-- 页脚收成一行落款：链接入口全部归头部导航，页尾不再重复倾倒。 -->
    <footer class="site-footer">
      <div class="container footer-quiet">
        <span class="footer-quiet-meta">© {{ today }} FOLIO</span>
        <nav class="footer-quiet-links" aria-label="页脚链接">
          <a href="/feed.xml">RSS</a>
          <span v-if="site.icpBeian" class="footer-filings">
            <a href="https://beian.miit.gov.cn/" target="_blank" rel="noopener noreferrer">{{ site.icpBeian }}</a>
            <a v-if="site.policeBeian" href="https://beian.mps.gov.cn/" target="_blank" rel="noopener noreferrer">{{ site.policeBeian }}</a>
          </span>
        </nav>
      </div>
    </footer>

    <Transition name="back-top">
      <button v-if="showBackTop && !headerTop" class="back-to-top" type="button" aria-label="回到顶部" title="回到顶部" @click="backToTop">
        <svg v-if="!reader" class="scroll-ring" viewBox="0 0 44 44" aria-hidden="true">
          <circle cx="22" cy="22" r="21" pathLength="100" />
        </svg>
        <Icon name="arrowUp" :size="18" />
      </button>
    </Transition>
    <ToastHost />
    <CommandPalette v-if="paletteReady" />
    <ConfirmHost v-if="confirmReady" />
  </div>
</template>
