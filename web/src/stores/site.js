import { reactive } from 'vue'
import { api } from '../api/client'

export const site = reactive({
  name: '知微',
  description: '一个人的知识花园，存放文章、手册与零散的思考。',
  // owner 是站主身份对象（服务端 siteInfo 已改成结构），name 供页脚等旧位置取用。
  owner: { name: 'weijia', github: '' },
  allowRegister: true,
  maxAttachmentMB: null,
  icpBeian: '',
  policeBeian: '',
  year: new Date().getFullYear(),
  loaded: false
})

export const BOOT_ELEMENT_ID = 'folio-boot'

// parseBoot 是纯函数：只负责把文本解析成 {site, home}，任何异常都收敛成 null。
// 单独拆出来是为了在 node 环境（无 DOM）里可测；readBoot 只做取文本。
export function parseBoot(text) {
  if (typeof text !== 'string' || text.trim() === '') return null
  try {
    const data = JSON.parse(text)
    if (!data || typeof data !== 'object') return null
    const home = data.home && typeof data.home === 'object' ? data.home : null
    const info = data.site && typeof data.site === 'object' ? data.site : null
    if (!home && !info) return null
    return { site: info, home }
  } catch {
    return null
  }
}

// readBoot 读取 Go 首屏注入的 <script type="application/json" id="folio-boot">。
// 内容只被解析、不执行，因此与 CSP script-src 'self' 不冲突。
export function readBoot() {
  if (typeof document === 'undefined') return null
  const el = document.getElementById(BOOT_ELEMENT_ID)
  if (!el) return null
  return parseBoot(el.textContent)
}

// 引导数据只服务「首次进入首页」：同一次会话里再次导航回 / 时数据可能已过期，
// 此时应由 fetch 兜底刷新。用一次性消费标记而不是删除 DOM 节点，避免破坏
// Vue 挂载容器的结构。
let bootTaken = false

// takeBoot 读取并消费首屏注入的站点数据。
export function takeBoot() {
  if (bootTaken) return null
  const boot = readBoot()
  bootTaken = !!boot
  return boot
}

// 首屏数据的唯一入口：App 的页脚/品牌、Home 的模块、About 的身份都从这里取。
// 两级去重，解决同一轮导航里的重复请求：
//  1) in-flight：同时发出的请求共享 Promise（App.onMounted 与路由组件几乎同时触发）；
//  2) 刚落地复用：路由组件是异步 chunk，App 那一发常常在它挂载前就已返回，
//     inflight 已释放；1 秒内复用刚拿到的数据，避免同一轮导航再打一发。
// /site 是全站唯一一次站点信息请求：并发共享同一个 inflight（App 与各页守卫
// 可能同时调用），loaded 后彻底短路。首页内容快照由 Home 单独消费。
let inflight = null

// loadSite 加载站点公开配置。
export function loadSite() {
  if (site.loaded) return Promise.resolve(site)
  // 首屏已是 Go 直出：先吃引导数据，避免重复打一发 /site。
  const boot = readBoot()
  if (boot?.site) {
    mergeSite(boot.site)
    return Promise.resolve(site)
  }
  if (!inflight) {
    inflight = api
      .get('/site')
      .then((data) => {
        if (data?.site) mergeSite(data.site)
        return site
      })
      .finally(() => {
        inflight = null
      })
  }
  return inflight
}

// mergeSite 将接口返回的站点配置合并到当前状态。
export function mergeSite(info) {
  if (!info) return
  Object.assign(site, info, { loaded: true })
}
