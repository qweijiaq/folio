<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { auth, logout, logoutLocal, refreshInbox, refreshMe } from './stores/auth'
import { createRealtimeLoginSync } from './composables/useRealtime'
import { markJsReady } from './composables/useReveal'
import { loadSite, site } from './stores/site'
import { coreFooter, isResourceRoute, menuLabelOf, siteMenu } from './data/siteMenu'
import { applyTheme, currentThemeLabel, setTheme, toggleTheme, ui } from './stores/ui'
import { applySketchCursor } from './composables/useSketchCursor'
import { lockBodyScroll, unlockBodyScroll } from './composables/useModal'
import { createKonami } from './utils/konami'
import { toast } from './stores/toast'
import Icon from './components/Icon.vue'
import BrandMark from './components/BrandMark.vue'
import UserAvatar from './components/UserAvatar.vue'
import ToastHost from './components/ToastHost.vue'
// 跨路由共享基线（按钮/表单/面板/文章头部/me 骨架等）；页面专属样式随路由 chunk 懒加载
import './styles/pages/global.css'
import CommandPalette from './components/CommandPalette.vue'
import ConfirmHost from './components/ConfirmHost.vue'
import PerfHud from './components/PerfHud.vue'
import ShortcutPanel from './components/ShortcutPanel.vue'
import DeveloperCard from './components/DeveloperCard.vue'
import RouteTransition from './components/RouteTransition.vue'
import FestivalDecor from './components/FestivalDecor.vue'
import SiteTerminal from './components/SiteTerminal.vue'

const router = useRouter()
const route = useRoute()
const menuOpen = ref(false)
const mobileOpen = ref(false)
const resourceOpen = ref(false)
let resourceTimer = null
// 开盘延时 120ms：鼠标横扫导航时逐个触发的 mouseenter 不该逐个闪开面板，
// 停留超过这个阈值才算「真的想看」。关盘仍是 200ms（够从按钮移到面板）。
let resourceOpenTimer = null
// 点击把面板「钉住」：鼠标用户的悬停已经先把面板打开了，再点一下就该固定住
// 而不是立刻关掉；钉住后移开鼠标也不收，直到 Esc / 外点 / 路由变化。
let resourcePinned = false
// 触发按钮的 DOM 引用：Esc 关闭后把焦点还回去，键盘用户不会掉到 body 上。
// 按钮在 v-for 里，字符串 ref 会被收集成数组，这里用函数 ref 只存当前元素。
const resourceTrigger = ref(null)
function setResourceTrigger(el) {
  if (el) resourceTrigger.value = el
}
const scrolled = ref(false)
const showBackTop = ref(false)
const shortcutOpen = ref(false)
const konamiOpen = ref(false)
const konami = createKonami()
const terminalOpen = ref(false)
let inboxTimer = null

const unreadTotal = computed(() => (auth.unread.messages || 0) + (auth.unread.notifications || 0) + (auth.unread.notices || 0))
const staff = computed(() => ['super_admin', 'admin'].includes(auth.user?.role))
// 主导航定案五项，桌面与移动菜单共用这一份数组：改一处两边同时生效，
// 避免出现「桌面叫知识库、移动还叫文档」这种两套词。
// 「合集」不再是主导航项，入口收在知识库页内（/series）。
const primaryNav = [
  { label: '文章', to: '/articles' },
  { label: '知识库', to: '/docs' },
  { label: '项目', to: '/projects' },
  { label: '时间线', to: '/timeline' },
  { label: '关于', to: '/about' },
  // 第五项不是跳转而是「资源」下拉：原先堆在 footer 的十几个资源入口全收在这里。
  { label: '资源', menu: true }
]

// ---- 资源入口（头部下拉 / 移动菜单 / footer 共用 siteMenu 这一份清单） ----

// 可见性口径与旧 footer 一致：staffOnly 只给 staff，needsAuth 只给已登录用户
// （/messages、/me 这类路由本身公开，未登录时进去是空的，入口就不该出现）。
function canSee(item) {
  if (item.staffOnly) return staff.value
  if (item.needsAuth) return Boolean(auth.user)
  return true
}

// 过滤后为空的分组整组不渲染（未登录时「参与」组的 staff 项都没了）。
const menuGroups = computed(() =>
  siteMenu
    .map((group) => ({ group: group.group, items: group.items.filter(canSee) }))
    .filter((group) => group.items.length > 0)
)

// footer 第一列只留核心五链（label 从 siteMenu 反查），RSS 单独补在末尾。
// 「参与」组不再单独占一列：头部资源下拉与移动菜单已经承载同一份清单，
// 页尾再列一遍是重复链接（staff / 登录项在 dropdown 里同样可达）。
const footerLinks = coreFooter.map((to) => ({ to, label: menuLabelOf(to) }))

// 主栏五项（文章 / 知识库 / 项目 / 时间线 / 关于）已经在主导航里各占一个坑，
// 分组里再出现同一入口就是重复链接；这里按 primaryNav 的 to 把它们从分组里
// 剔掉，剩下的才是「主栏之外」的长尾入口。桌面下拉与移动菜单共用这份过滤，
// 过滤后为空的分组整组不渲染。
const primaryPaths = new Set(primaryNav.filter((item) => item.to).map((item) => item.to))

function dropPrimaryPaths(groups) {
  return groups
    .map((group) => ({ group: group.group, items: group.items.filter((item) => !primaryPaths.has(item.to)) }))
    .filter((group) => group.items.length > 0)
}

// 桌面下拉：只剔主栏五项，「参与」与「工具」组的内容保留。
const panelGroups = computed(() => dropPrimaryPaths(menuGroups.value))

// 移动菜单再多剔一项：「我的」固定在菜单末尾，分组里不重复（也会让
// 「当前页只点亮一项」的守卫误判成两项）。
const mobileGroups = computed(() =>
  dropPrimaryPaths(menuGroups.value)
    .map((group) => ({ group: group.group, items: group.items.filter((item) => item.to !== '/me') }))
    .filter((group) => group.items.length > 0)
)
const writeTarget = computed(() => (auth.user ? '/write' : { path: '/login', query: { redirect: '/write' } }))
const today = new Date().getFullYear()

async function doLogout() {
  await logout()
  menuOpen.value = false
  mobileOpen.value = false
  toast('已退出登录')
  router.push('/')
}

function onDocumentClick(event) {
  if (!event.target.closest('.user-menu')) menuOpen.value = false
  // 资源下拉：点面板内部（含触发按钮）不算「外部点击」。
  if (!event.target.closest('.nav-resource-wrap')) closeResource()
}

// ---- 资源下拉：hover 自动开合（120ms 开盘 / 200ms 关盘），
// 点击也能开（触屏与键盘）；Esc / 外点 / 路由变化一律关。不做 modal，
// 所以不接管焦点与滚动锁，面板只是 header 层叠上下文里的一块绝对定位区域。
function clearResourceTimer() {
  if (resourceTimer) {
    window.clearTimeout(resourceTimer)
    resourceTimer = null
  }
}

function clearResourceOpenTimer() {
  if (resourceOpenTimer) {
    window.clearTimeout(resourceOpenTimer)
    resourceOpenTimer = null
  }
}

// hover 进入：先撤掉可能已经排上的关盘定时器（鼠标在 200ms 内折返回来），
// 再排 120ms 的开盘。鼠标一路横扫过去的话，mouseenter 的下一个 mouseleave
// 会把还没到期的开盘取消掉，面板自始至终不出现。
function scheduleOpenResource() {
  clearResourceTimer()
  if (resourceOpen.value) return
  clearResourceOpenTimer()
  resourceOpenTimer = window.setTimeout(() => {
    resourceOpenTimer = null
    resourceOpen.value = true
  }, 120)
}

// 延时关只用于 hover 离开：鼠标从按钮移向面板时经过的这段位移不该闪断。
function scheduleCloseResource() {
  if (resourcePinned) return
  clearResourceOpenTimer()
  clearResourceTimer()
  resourceTimer = window.setTimeout(() => {
    resourceTimer = null
    if (!resourcePinned) resourceOpen.value = false
  }, 200)
}

function closeResource() {
  resourcePinned = false
  clearResourceTimer()
  clearResourceOpenTimer()
  resourceOpen.value = false
}

// 点击的三个来源都要照顾：
// - 鼠标：悬停已打开面板，点击只把它钉住（否则「hover 开 → 点一下想进去」会关掉）；
// - 触屏：没有 hover，第一次点就是打开；
// - 键盘：Tab 到按钮后回车/空格同为点击，钉住后 Esc 关闭。
function toggleResource() {
  clearResourceOpenTimer()
  resourcePinned = !resourcePinned
  if (resourcePinned) {
    clearResourceTimer()
    resourceOpen.value = true
  } else {
    closeResource()
  }
}

function onScroll() {
  scrolled.value = window.scrollY > 8
  showBackTop.value = window.scrollY > 600
}

function backToTop() {
  window.scrollTo({ top: 0, behavior: 'smooth' })
}

function openSearch() {
  // 菜单与浮层不能叠着：浮层关掉后不该看到后面还开着的移动菜单。
  mobileOpen.value = false
  ui.searchOpen = true
}

function onNavClick(path) {
  if (route.path === path) {
    window.scrollTo({ top: 0, behavior: 'smooth' })
  }
}

// 高亮口径：前缀匹配（/docs/123 归到知识库），但只认整段路径边界，
// 免得 /articlex 这种未来路径误点亮 /articles。合集从主导航移走后
// 仍属于「知识库」入口下的内容，/series 也会点亮知识库。
function isNavActive(to) {
  if (route.path === to || route.path.startsWith(`${to}/`)) return true
  if (to === '/docs' && (route.path === '/series' || route.path.startsWith('/series/'))) return true
  return false
}

// 「资源」是下拉按钮而不是跳转链接，挂不上 RouterLink 的 active-class；
// 当前路由属于 siteMenu 里任一资源入口（/media、/faq、/links…）时按钮自身点亮，
// 与主五链同款 .nav-link.is-active，读者才知道自己在哪一区里。判定口径收在
// siteMenu.isResourceRoute（纯函数，vitest 覆盖），这里只做接线。
const resourceRouteActive = computed(() => isResourceRoute(route.path))

function onKeydown(event) {
  const tag = (event.target.tagName || '').toLowerCase()
  const typing = tag === 'input' || tag === 'textarea' || tag === 'select' || event.target.isContentEditable
  if ((event.key === '/' && !typing) || ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k')) {
    event.preventDefault()
    mobileOpen.value = false
    ui.searchOpen = true
  }
  // ? 打开快捷键面板：只在非输入区触发；Shift+/ 在多数键盘上就是 ?，这里按 key 判断更稳。
  if (event.key === '?' && !typing && !event.metaKey && !event.ctrlKey && !event.altKey) {
    event.preventDefault()
    mobileOpen.value = false
    menuOpen.value = false
    shortcutOpen.value = true
  }
  // Konami 彩蛋：输入区不触发；命中后切终端主题并开名片，再命中一次关名片（主题保留）。
  if (!typing) {
    const hit = konami.feed(event.key)
    if (hit) {
      setTheme('terminal')
      konamiOpen.value = !konamiOpen.value
    }
  }
  // 终端彩蛋：Ctrl+`（反引号）打开，不放主导航。
  if ((event.ctrlKey || event.metaKey) && (event.key === '`' || event.code === 'Backquote')) {
    event.preventDefault()
    terminalOpen.value = !terminalOpen.value
  }
  if (event.key === 'Escape') {
    // searchOpen 的 Esc 关闭移交 CommandPalette 的 useModal（浮层栈栈顶语义），
    // 此处不再无条件清 searchOpen，避免灯箱等上层浮层可见时 Esc 误关下层面板。
    // 资源面板开着时 Esc 关闭并把焦点还给触发按钮：面板里的链接随即卸载，
    // 不还焦点的话键盘焦点会掉回 body，再想开合得从页首重新 Tab。
    const resourceWasOpen = resourceOpen.value
    mobileOpen.value = false
    menuOpen.value = false
    closeResource()
    if (resourceWasOpen) resourceTrigger.value?.focus()
  }
}

function onUnauthorized() {
  // 未登录时的 401（比如首屏探活）不打扰用户；只有登录态失效才提示并跳登录。
  if (!auth.user) return
  logoutLocal()
  toast('登录状态已失效，请重新登录', 'error')
  if (route.path !== '/login') {
    router.push({ path: '/login', query: { redirect: route.fullPath } })
  }
}

function onRealtimeEvent(event) {
  // App 只管未读角标：收到服务端推送的任何 inbox 相关事件就刷一次计数。
  // 私信内容的渲染归 Messages 页自己监听处理，避免双份逻辑。
  const data = event.detail || {}
  if (data.type === 'notification' || data.type === 'message' || data.type === 'notice') {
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
    closeResource()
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
function onWideViewport(event) {
  if (event.matches) mobileOpen.value = false
}

onMounted(() => {
  // 给 <html> 打上 js-ready：首页 .reveal 的隐藏态只在这个类下生效，
  // 所以 SSR 壳与禁 JS 访问始终可见（见 styles/base.css 的首页模块入场段）。
  markJsReady()
  applyTheme()
  applySketchCursor()
  loadSite()
  refreshMe()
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
  clearResourceTimer()
  clearResourceOpenTimer()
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
        <RouterLink to="/" class="brand" aria-label="知微首页">
          <span class="brand-mark"><BrandMark :animate="route.path === '/'" /></span>
          <span class="brand-name">{{ site.name }}</span>
        </RouterLink>

        <nav class="primary-nav" aria-label="主导航">
          <template v-for="item in primaryNav" :key="item.label">
            <div
              v-if="item.menu"
              class="nav-resource-wrap"
              @mouseenter="scheduleOpenResource"
              @mouseleave="scheduleCloseResource"
            >
              <button
                :ref="setResourceTrigger"
                class="nav-link nav-resource"
                type="button"
                aria-haspopup="dialog"
                aria-controls="resource-panel"
                :aria-expanded="resourceOpen ? 'true' : 'false'"
                :class="{ 'is-active': resourceOpen || resourceRouteActive }"
                @click="toggleResource"
              >
                {{ item.label }}
                <Icon name="chevronDown" :size="14" />
              </button>
              <Transition name="dropdown">
                <div v-if="resourceOpen" id="resource-panel" class="resource-panel">
                  <div v-for="group in panelGroups" :key="group.group" class="resource-group">
                    <h3>{{ group.group }}</h3>
                    <ul>
                      <li v-for="entry in group.items" :key="entry.to">
                        <a v-if="entry.external" :href="entry.to" @click="closeResource">{{ entry.label }}</a>
                        <RouterLink
                          v-else
                          :to="entry.to"
                          :class="{ 'is-active': isNavActive(entry.to) }"
                          @click="closeResource"
                        >
                          {{ entry.label }}
                        </RouterLink>
                      </li>
                    </ul>
                  </div>
                </div>
              </Transition>
            </div>
            <RouterLink
              v-else
              :to="item.to"
              class="nav-link"
              :class="{ 'is-active': isNavActive(item.to) }"
              @click="onNavClick(item.to)"
            >
              {{ item.label }}
            </RouterLink>
          </template>
          <RouterLink v-if="auth.user" to="/ask" class="nav-link" active-class="is-active">问 AI</RouterLink>
        </nav>

        <div class="header-actions">
          <button class="icon-btn" type="button" aria-label="搜索" title="搜索（/ 或 ⌘K）" @click="openSearch">
            <Icon name="search" :size="19" />
          </button>
          <button
            class="icon-btn"
            type="button"
            :aria-label="`切换主题（当前${currentThemeLabel()}）`"
            :title="`主题：${currentThemeLabel()}（点击切换）`"
            @click="toggleTheme"
          >
            <Icon :name="ui.theme === 'dark' ? 'sun' : ui.theme === 'terminal' ? 'terminal' : ui.theme === 'paper' ? 'paper' : 'moon'" :size="18" />
          </button>
          <RouterLink v-if="auth.user" to="/messages" class="icon-btn badge-holder" aria-label="消息" title="消息">
            <Icon name="message" :size="19" />
            <span v-if="unreadTotal" class="nav-badge">{{ unreadTotal > 9 ? '9+' : unreadTotal }}</span>
          </RouterLink>
          <RouterLink v-if="staff" to="/publish" class="icon-btn" aria-label="发布助手" title="发布助手">
            <Icon name="spark" :size="18" />
          </RouterLink>
          <RouterLink v-if="staff" to="/admin" class="icon-btn" aria-label="管理后台" title="管理后台">
            <Icon name="settings" :size="18" />
          </RouterLink>
          <RouterLink v-if="staff" :to="writeTarget" class="btn btn-primary btn-sm write-btn">
            <Icon name="edit" :size="15" />
            写文章
          </RouterLink>

          <div v-if="auth.user" class="user-menu">
            <button class="avatar-button" type="button" aria-label="用户菜单" @click.stop="menuOpen = !menuOpen">
              <UserAvatar :username="auth.user.username" :nickname="auth.user.nickname" :size="32" />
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
                <RouterLink :to="`/u/${auth.user.username}`" class="dropdown-item">
                  <Icon name="user" :size="16" /> 我的主页
                </RouterLink>
                <RouterLink to="/me" class="dropdown-item">
                  <Icon name="settings" :size="16" /> {{ staff ? '创作与设置' : '我的空间' }}
                </RouterLink>
                <RouterLink v-if="staff" to="/write" class="dropdown-item">
                  <Icon name="edit" :size="16" /> 写点什么
                </RouterLink>
                <RouterLink v-if="staff" to="/publish" class="dropdown-item">
                  <Icon name="spark" :size="16" /> 发布助手
                </RouterLink>
                <RouterLink to="/messages" class="dropdown-item">
                  <Icon name="message" :size="16" /> 消息
                  <span v-if="unreadTotal" class="inline-badge">{{ unreadTotal }}</span>
                </RouterLink>
                <RouterLink to="/ask" class="dropdown-item">
                  <Icon name="spark" :size="16" /> 问 AI
                </RouterLink>
                <button class="dropdown-item dropdown-item--danger" type="button" @click="doLogout">
                  <Icon name="logout" :size="16" /> 退出登录
                </button>
              </div>
            </Transition>
          </div>
          <RouterLink v-else class="nav-login" :to="{ path: '/login', query: { redirect: route.fullPath } }">登录</RouterLink>

          <button class="icon-btn mobile-toggle" type="button" aria-label="菜单" @click.stop="mobileOpen = !mobileOpen">
            <Icon :name="mobileOpen ? 'close' : 'menu'" :size="21" />
          </button>
        </div>
      </div>

      <Transition name="search-slide">
        <nav v-if="mobileOpen" class="mobile-nav" aria-label="移动端导航">
          <div class="container">
            <button class="mobile-link mobile-link--button" type="button" @click="openSearch">
              <Icon name="search" :size="16" />
              搜索
            </button>
            <RouterLink
              v-for="item in primaryNav.filter((entry) => !entry.menu)"
              :key="item.to"
              :to="item.to"
              class="mobile-link"
              :class="{ 'is-active': isNavActive(item.to) }"
            >
              {{ item.label }}
            </RouterLink>
            <div v-for="group in mobileGroups" :key="group.group" class="mobile-group">
              <h3 class="mobile-group-title">{{ group.group }}</h3>
              <template v-for="entry in group.items" :key="entry.to">
                <a v-if="entry.external" class="mobile-link mobile-link--sub" :href="entry.to">{{ entry.label }}</a>
                <RouterLink
                  v-else
                  :to="entry.to"
                  class="mobile-link mobile-link--sub"
                  :class="{ 'is-active': isNavActive(entry.to) }"
                >
                  {{ entry.label }}
                </RouterLink>
              </template>
            </div>
            <RouterLink v-if="auth.user" to="/me" class="mobile-link">我的</RouterLink>
            <RouterLink v-else :to="{ path: '/login', query: { redirect: route.fullPath } }" class="mobile-link">登录</RouterLink>
          </div>
        </nav>
      </Transition>
    </header>

    <main id="main" class="site-main">
      <RouteTransition />
    </main>

    <footer class="site-footer">
      <div class="container">
        <div class="footer-top">
          <div class="footer-brand">
            <RouterLink to="/" class="brand">
              <span class="brand-mark"><BrandMark /></span>
              <span class="brand-name">{{ site.name }}</span>
            </RouterLink>
            <p>{{ site.description }}</p>
          </div>
          <div class="footer-cols">
            <div class="footer-col">
              <h4>浏览</h4>
              <RouterLink v-for="entry in footerLinks" :key="entry.to" :to="entry.to">{{ entry.label }}</RouterLink>
              <a href="/feed.xml">RSS 订阅</a>
            </div>
          </div>
        </div>
        <div class="footer-bottom">
          <span>© {{ today }} {{ site.name }} · 由 {{ site.owner.name }} 维护</span>
          <span v-if="site.icpBeian || site.policeBeian" class="footer-filings">
            <a v-if="site.icpBeian" href="https://beian.miit.gov.cn/" target="_blank" rel="noopener noreferrer">{{ site.icpBeian }}</a>
            <a v-if="site.policeBeian" href="https://beian.mps.gov.cn/" target="_blank" rel="noopener noreferrer">{{ site.policeBeian }}</a>
          </span>
          <span class="footer-meta">手写 CSS · 生成式封面与头像</span>
        </div>
      </div>
    </footer>

    <Transition name="back-top">
      <button v-if="showBackTop" class="back-to-top" type="button" aria-label="回到顶部" title="回到顶部" @click="backToTop">
        <Icon name="arrowUp" :size="18" />
      </button>
    </Transition>
    <ToastHost />
    <FestivalDecor :enabled="ui.festivalDecor" />
    <PerfHud />
    <ShortcutPanel v-model:open="shortcutOpen" />
    <DeveloperCard v-model:open="konamiOpen" />
    <CommandPalette />
    <ConfirmHost />
    <SiteTerminal :open="terminalOpen" @close="terminalOpen = false" />
  </div>
</template>
