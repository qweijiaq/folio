import { expect, test } from '@playwright/test'
import { login, loginHeadersWithIP } from './helpers'

test('文章标题在宽屏用足行宽，窄屏自然折行', async ({ page }) => {
  const title = '从模型到应用，深入理解智能体的工具调用、上下文管理与多轮任务执行机制'
  await page.route('**/api/docs/2', async route => {
    const response = await route.fetch()
    const json = await response.json()
    json.doc.title = title
    await route.fulfill({ response, json })
  })
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/articles/2')
  const heading = page.locator('.article-head h1')
  await expect(heading).toHaveText(title)
  const lines = () => heading.evaluate(el => Math.round(el.offsetHeight / parseFloat(getComputedStyle(el).lineHeight)))
  expect(await lines()).toBe(1)
  await page.setViewportSize({ width: 375, height: 812 })
  expect(await lines()).toBeGreaterThan(1)
  expect(await heading.evaluate(el => el.scrollWidth <= el.clientWidth && el.getBoundingClientRect().right <= innerWidth)).toBe(true)
})

test('写作页显示附件限额并允许上传 12 MB 文件', async ({ page }) => {
  await page.setExtraHTTPHeaders(loginHeadersWithIP('10.44.53.17'))
  await login(page)
  await page.goto('/write?attachments=1')
  const field = page.locator('.attachment-field')
  await expect(field).toBeVisible()
  await expect(field).toContainText('单个 ≤ 50 MB')
  await field.locator('input[type=file]').setInputFiles({
    name: 'manual.pdf', mimeType: 'application/pdf', buffer: Buffer.alloc(12 << 20, 65)
  })
  await expect(field.locator('.attachment-editor-row')).toContainText('manual.pdf')
})
