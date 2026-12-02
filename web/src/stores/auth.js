import { reactive } from 'vue'
import { api } from '../api/client'

export const auth = reactive({
  user: null,
  ready: false,
  unread: { messages: 0, notifications: 0, notices: 0 }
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

async function loadMe() {
  try {
    const data = await api.get('/me')
    auth.user = data.user
    await refreshInbox()
  } catch {
    // 401 视为未登录；其他错误也保持原有行为清空用户态。
    auth.user = null
  } finally {
    auth.ready = true
  }
  return auth.user
}

export async function refreshInbox() {
  if (!loggedIn()) return
  try {
    auth.unread = await api.get('/inbox')
  } catch {
    /* ignore */
  }
}

export async function login(username, password, captcha = {}) {
  const data = await api.post('/auth/login', { username, password, ...captcha })
  auth.user = data.user
  await refreshInbox()
  return data.user
}

export async function loginWithEmail(email, code) {
  const data = await api.post('/auth/email/login', { email, code })
  auth.user = data.user
  await refreshInbox()
  return data.user
}

export async function loginWithQQTicket(ticket) {
  const data = await api.post('/auth/qq/exchange', { ticket })
  auth.user = data.user
  await refreshInbox()
  return data.user
}

export async function register(payload) {
  const data = await api.post('/auth/register', payload)
  auth.user = data.user
  await refreshInbox()
  return data.user
}

export async function logout() {
  try {
    await api.post('/auth/logout')
  } catch {
    /* 服务端不可用时仍然完成本地登出 */
  }
  logoutLocal()
}

export function logoutLocal() {
  auth.user = null
  auth.unread = { messages: 0, notifications: 0, notices: 0 }
}
