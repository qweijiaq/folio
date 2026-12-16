import { createApp } from 'vue'
import App from './App.vue'
import { ui } from './stores/ui'
import router from './router'
import './styles/base.css'
import './styles/components.css'
import './styles/pages/home.css'
import './styles/controls.css'

const app = createApp(App).use(router)
function mount() {
  const focused = document.activeElement?.matches('[data-boot-theme]')
  ui.theme = document.documentElement.dataset.theme || ui.theme
  app.mount('#app')
  document.dispatchEvent(new Event('folio:mounted'))
  if (focused) document.querySelector('.theme-toggle')?.focus({ preventScroll: true })
}

// 路由就绪前保留服务端直出的顶栏和首页内容。
if (document.querySelector('#app .site-header')) router.isReady().then(mount)
else mount()

// 离线阅读：仅生产环境在 load 后注册 Service Worker。
import('./composables/useServiceWorker').then(({ registerServiceWorker }) => registerServiceWorker())
