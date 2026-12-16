import { expect, test } from '@playwright/test'
import { login, apiLogin, authHeader } from './helpers'

test.use({ extraHTTPHeaders: { 'X-Forwarded-For': '10.63.71.81' } })

test('用户管理在窄屏中生成邀请、返回记录、统一保存注册设置', async ({ page }) => {
  await login(page)
  await page.setViewportSize({ width: 375, height: 812 })
  await page.goto('/admin?tab=users')
  const trigger = page.getByRole('button', { name: '邀请用户', exact: true })
  await trigger.click()
  const dialog = page.getByRole('dialog', { name: '邀请用户' })
  const note = '临时邀请' + Date.now()
  await dialog.locator('#invite-note').fill(note)
  const days = dialog.locator('#invite-days')
  await days.press('Enter')
  await expect(page.getByRole('listbox')).toBeVisible()
  await page.keyboard.press('Home')
  await page.keyboard.press('Enter')
  await expect(days).toContainText('1 天')
  await dialog.getByText('生成邀请链接').click()
  await expect(dialog.locator('#invite-url')).toHaveValue(/register\?invite=/)
  await page.keyboard.press('Escape')
  await expect(trigger).toBeFocused()
  await page.getByText('邀请记录', { exact: true }).first().click()
  await expect(page.getByText(note)).toBeVisible()
  await page.getByText('注册设置', { exact: true }).first().click()
  const settings = page.getByRole('dialog', { name: '注册设置' })
  await expect(settings.getByText('登录图形验证码')).toBeVisible()
  await expect(settings.locator('input:disabled')).toHaveCount(1)
  await expect(settings.locator('button[type=submit]')).toHaveCount(1)
  expect(await settings.evaluate(el => el.scrollWidth <= el.clientWidth)).toBeTruthy()
  await page.keyboard.press('Escape')
  await expect(settings).toBeHidden()
})

test('阅读操作随窗口迁移，字号有下限，收起时焦点回到触发按钮', async ({ page, request }) => {
  const { items } = await (await request.get('/api/docs?kind=doc&pageSize=1')).json()
  await page.goto('/docs/' + items[0].id)
  await expect(page.locator('#reading-side .sheet-actions')).toBeVisible()
  await page.setViewportSize({ width: 375, height: 812 })
  const bar = page.locator('.sheet-actions.actions-inline')
  const settings = bar.getByRole('button', { name: '阅读设置' })
  await settings.click()
  const smaller = bar.getByLabel('减小字号')
  await smaller.click()
  await expect(smaller).toBeDisabled()
  await bar.getByLabel('增大字号').press('Escape')
  await expect(settings).toBeFocused()
  await bar.getByText('更多', { exact: true }).click()
  await expect(bar.getByText('打印')).toBeVisible()
})

test('附件列表能定位到原文编辑器', async ({ page, request }) => {
  await login(page)
  const headers = authHeader(await apiLogin(request))
  const title = '临时附件' + Date.now()
  const res = await request.post('/api/docs', { headers, data: {
    title, kind: 'article', status: 'draft', content: '正文',
    attachments: [{ kind: 'link', title: '参考', url: 'https://example.org/' }]
  } })
  expect(res.ok()).toBeTruthy()
  const { doc } = await res.json()
  try {
    await page.goto('/admin?tab=attachments')
    await page.locator('article').filter({ hasText: title }).getByText('管理附件').click()
    await expect(page.locator('.attachment-field button').first()).toBeFocused()
  } finally {
    await request.delete('/api/docs/' + doc.id, { headers })
  }
})

test('收藏与浏览历史沿用同一组筛选', async ({ page }) => {
  await login(page)
  await page.goto('/me?tab=favorites')
  const search = page.getByLabel('搜索阅读内容')
  await search.fill('示例')
  const kind = page.getByRole('combobox', { name: '阅读类型' })
  await kind.click()
  await page.getByRole('option', { name: '文档', exact: true }).click()
  await page.locator('.panel-tabs').getByText('浏览历史').click()
  await expect(search).toHaveValue('示例')
  await expect(kind).toContainText('文档')
})
