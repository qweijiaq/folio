<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { auth, logout, logoutLocal, refreshInbox, refreshMe } from './stores/auth'
import { createRealtimeLoginSync } from './composables/useRealtime'
import { markJsReady } from './composables/useReveal'
import { loadSite, site } from './stores/site'
import { applyTheme, currentThemeLabel, setTheme, toggleTheme, ui } from './stores/ui'
import { applySketchCursor } from './composables/useSketchCursor'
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
  { label: '关于', to: '/about' }
]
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
    mobileOpen.value = false
    menuOpen.value = false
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
    ui.searchOpen = false
    refreshInbox()
  }
)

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
          <RouterLink
            v-for="item in primaryNav"
            :key="item.to"
            :to="item.to"
            class="nav-link"
            :class="{ 'is-active': isNavActive(item.to) }"
            @click="onNavClick(item.to)"
          >
            {{ item.label }}
          </RouterLink>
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
              v-for="item in primaryNav"
              :key="item.to"
              :to="item.to"
              class="mobile-link"
              :class="{ 'is-active': isNavActive(item.to) }"
            >
              {{ item.label }}
            </RouterLink>
            <RouterLink v-if="staff" to="/publish" class="mobile-link">发布助手</RouterLink>
            <RouterLink v-if="staff" to="/admin" class="mobile-link">管理后台</RouterLink>
            <RouterLink v-if="auth.user" to="/messages" class="mobile-link">消息</RouterLink>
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
              <RouterLink to="/articles">全部文章</RouterLink>
              <RouterLink to="/docs">知识库</RouterLink>
              <RouterLink to="/media">资源库</RouterLink>
              <RouterLink to="/faq">问答</RouterLink>
              <RouterLink to="/reading">书单影音</RouterLink>
              <RouterLink to="/reports">报告</RouterLink>
              <RouterLink to="/shouts">留言墙</RouterLink>
              <RouterLink to="/questions">提问箱</RouterLink>
              <RouterLink to="/collections">策展</RouterLink>
              <RouterLink to="/timeline">时间线</RouterLink>
              <RouterLink to="/knowledge-map">知识地图</RouterLink>
              <RouterLink to="/projects">项目墙</RouterLink>
              <RouterLink to="/series">合集</RouterLink>
              <RouterLink to="/search">搜索</RouterLink>
              <RouterLink to="/links">导航</RouterLink>
              <RouterLink to="/changelog">变更日志</RouterLink>
              <RouterLink to="/about">关于本站</RouterLink>
              <a href="/feed.xml">RSS 订阅</a>
            </div>
            <div class="footer-col">
              <h4>参与</h4>
              <RouterLink v-if="staff" to="/write">写文章</RouterLink>
              <RouterLink v-if="staff" to="/publish">发布助手</RouterLink>
              <RouterLink v-if="staff" to="/admin">管理后台</RouterLink>
              <RouterLink to="/messages">消息</RouterLink>
              <RouterLink v-if="auth.user" to="/ask">问 AI</RouterLink>
              <RouterLink to="/me">我的主页</RouterLink>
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
