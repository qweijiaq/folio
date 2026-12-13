import { createApp } from 'vue'
import App from './App.vue'
import router from './router'
import './styles/base.css'
import './styles/components.css'
import './styles/pages/home.css'
import './styles/controls.css'

const app = createApp(App).use(router)
// 保留 Go 直出的首页直到路由就绪，避免首屏被空的 RouterView 清掉。
if (document.querySelector('#app > .home-page')) {
  router.isReady().then(() => app.mount('#app'))
} else {
  app.mount('#app')
}

// 离线阅读：仅生产环境在 load 后注册 Service Worker。
import('./composables/useServiceWorker').then(({ registerServiceWorker }) => registerServiceWorker())
