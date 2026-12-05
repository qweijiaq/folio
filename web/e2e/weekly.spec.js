import { expect, test } from '@playwright/test'

// 邮件周报确认链路：邮件里的链接形如
//   /weekly?token=…                      （确认，后端 GET /api/weekly/confirm 再 302 回 status）
//   /weekly?token=…&action=unsubscribe   （退订，前端带 token POST /api/weekly/unsubscribe）
// 前端此前完全不读 token，double opt-in 永远走不完，这里把三态钉住。

test('假 token 打开 /weekly 显示链接无效', async ({ page }) => {
  await page.goto('/weekly?token=not-a-real-token')
  await expect(page.locator('.weekly-result')).toHaveText(/链接无效或已过期/)
  await expect(page.locator('.weekly-result')).toHaveClass(/is-error/)
  // 结果页仍然是订阅页，能直接在下面重订。
  await expect(page.locator('#weekly-email')).toBeVisible()
})

test('确认成功的状态由后端 302 带回，前端渲染成功态', async ({ page, request }) => {
  // 直接走服务端确认路由：无效 token 也必须 302 回 status=invalid（不落在 JSON 错误上）。
  const res = await request.get('/api/weekly/confirm?token=bogus', { maxRedirects: 0 })
  expect(res.status()).toBe(302)
  expect(res.headers()['location']).toContain('/weekly?status=invalid')

  await page.goto('/weekly?status=confirmed')
  await expect(page.locator('.weekly-result')).toHaveText(/订阅已确认/)
  await expect(page.locator('.weekly-result')).not.toHaveClass(/is-error/)
})

test('带 action=unsubscribe 的链接走退订接口并显示已退订', async ({ page }) => {
  await page.goto('/weekly?token=not-a-real-token&action=unsubscribe')
  await expect(page.locator('.weekly-result')).toHaveText(/已退订/)
  // 退订后 URL 换成结果态，token 从地址栏消失（刷新不会重复打接口）。
  await expect(page).toHaveURL(/\/weekly\?status=unsubscribed$/)
})

test('工具组里有邮件周报入口，能点进订阅页', async ({ page }) => {
  await page.goto('/articles')
  await page.locator('.nav-resource').click()
  const link = page.locator('.resource-panel').getByRole('link', { name: '邮件周报' })
  await expect(link).toBeVisible()
  await link.click()
  await page.waitForURL('**/weekly')
  await expect(page.getByRole('heading', { name: '邮件周报', level: 1 })).toBeVisible()
  await expect(page.locator('.weekly-form')).toBeVisible()
})
