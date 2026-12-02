import { expect } from '@playwright/test'

export const demoPassword = 'folio1234'

export async function login(page, username = 'weijia') {
  await page.goto('/login')
  await page.fill('#login-username', username)
  await page.fill('#login-password', demoPassword)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await page.waitForURL((url) => !url.pathname.startsWith('/login'))
  await expect(page.locator('.user-menu')).toBeVisible()
}

export async function apiLogin(request, username = 'weijia', headers = {}) {
  const res = await request.post('/api/auth/login', {
    headers,
    data: { username, password: demoPassword }
  })
  expect(res.ok()).toBeTruthy()
  return (await res.json()).token
}

// loginHeadersWithIP 给登录请求一个独立的 X-Forwarded-For：登录接口按客户端 IP
// 限流（20 次 / 5 分钟），全量套件里多个 spec 反复登录会撞上这条线。
// 服务端默认信任本机与私网段，所以换一个私网地址就等于换一个限流桶。
export function loginHeadersWithIP(ip) {
  return { 'X-Forwarded-For': ip }
}

export function authHeader(token) {
  return { Authorization: `Bearer ${token}` }
}
