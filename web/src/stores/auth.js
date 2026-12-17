import { reactive } from 'vue'
import { api } from '../api/client'

export const auth = reactive({
  user: null,
  ready: false,
  unread: { messages: 0, notifications: 0 }
})

// 登录状态由服务端会话（httpOnly Cookie）驱动：refreshMe 探活成功即已登录，
// 401 即未登录。前端不再持久化任何令牌。
export function loggedIn() {
  return Boolean(auth.user)
}

let meInFlight = null

// 首屏时路由守卫与 App 挂载会同时探活，合并为一次 /me 请求。
export function refreshMe() {
  if (!meInFlight) {
    meInFlight = loadMe().finally(() => {
      meInFlight = null
    })
  }
  return meInFlight
}

// loadMe 探活当前会话并同步用户与未读状态。
async function loadMe() {
  try {
    // 用 /session 而不是 /me 探活：未登录时它返回 200 + user:null。
    // 公开站每个访客首屏都探活，用 /me 会在控制台与监控里留下一条 401，
    // 真正的未授权访问被噪音淹没。
    const data = await api.get('/session')
    auth.user = data.user || null
    // 只有这次探活明确"未登录"才清角标；顺带在已登录时刷新未读数。
    if (auth.user) {
      await refreshInbox()
    } else {
      auth.unread = { messages: 0, notifications: 0 }
    }
  } catch (err) {
    // 网络抖动、超时、503（数据库瞬断）都不该把人踢下线：那只是这一次探活失败，
    // 会话本身没被吊销，清掉用户态会连带触发登出流程、清草稿与未读角标。
    if (err?.status === 401 || err?.status === 403) {
      auth.user = null
    }
  } finally {
    auth.ready = true
  }
  return auth.user
}

// refreshInbox 刷新私信与通知未读数。
export async function refreshInbox() {
  if (!loggedIn()) return
  try {
    auth.unread = await api.get('/inbox')
  } catch {
    /* ignore */
  }
}

// login 使用账号密码登录。
export async function login(username, password, captcha = {}) {
  const data = await api.post('/auth/login', { username, password, ...captcha })
  auth.user = data.user
  await refreshInbox()
  return data.user
}

// loginWithEmail 使用邮箱验证码登录。
export async function loginWithEmail(email, code) {
  const data = await api.post('/auth/email/login', { email, code })
  auth.user = data.user
  await refreshInbox()
  return data.user
}

// loginWithQQTicket 使用 QQ 登录票据换取会话。
export async function loginWithQQTicket(ticket) {
  const data = await api.post('/auth/qq/exchange', { ticket })
  auth.user = data.user
  await refreshInbox()
  return data.user
}

// register 注册账号并自动登录。
export async function register(payload) {
  const data = await api.post('/auth/register', payload)
  auth.user = data.user
  await refreshInbox()
  return data.user
}

// logout 调用服务端登出并清理本地用户状态。
export async function logout() {
  try {
    await api.post('/auth/logout')
  } catch {
    /* 服务端不可用时仍然完成本地登出 */
  }
  logoutLocal()
}

// logoutLocal 清理本地登录状态与用户缓存。
export function logoutLocal() {
  clearUserData(auth.user?.id)
  auth.user = null
  auth.unread = { messages: 0, notifications: 0 }
}

// 登出时清掉该用户在本机的数据缓存（base64 图片、草稿、搜索历史）与 AI 密钥；
// 设备偏好（folio.theme、folio.ai.provider、阅读设置等）保留不动。
export function clearUserData(uid) {
  try {
    const ls = globalThis.localStorage
    if (ls) {
      // 遗留键：搜索历史命名空间化（folio.search.history.<uid>）之前的旧全局键。
      // Search.vue 已不再读写它，登出时一次性清掉，避免升级用户的旧数据永久残留。
      ls.removeItem('folio.search.history')
    }
    if (ls && uid !== undefined && uid !== null) {
      const marker = String(uid)
      ls.removeItem(`folio.publish.images.v1.${marker}`)
      ls.removeItem(`folio.search.history.${marker}`)
      const draftPrefix = `folio.draft:${marker}:`
      for (let i = ls.length - 1; i >= 0; i -= 1) {
        const key = ls.key(i)
        if (key && key.startsWith(draftPrefix)) ls.removeItem(key)
      }
    }
    const ss = globalThis.sessionStorage
    if (ss) {
      for (let i = ss.length - 1; i >= 0; i -= 1) {
        const key = ss.key(i)
        if (key && (key.startsWith('folio.ai.key.') || key.startsWith(`folio.refresh:${uid}:`))) ss.removeItem(key)
      }
    }
  } catch {
    /* 隐私模式等存储不可用时静默跳过 */
  }
}
