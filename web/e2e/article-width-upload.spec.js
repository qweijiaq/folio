import { expect, test } from '@playwright/test'
import { login, loginHeadersWithIP } from './helpers'

test('文章标题和摘要在宽屏用足行宽，窄屏自然折行', async ({ page }) => {
  const title = '从模型到应用，深入理解智能体的工具调用、上下文管理与多轮任务执行机制'
  const abstract = '这篇文章从一个具体任务出发，介绍智能体如何理解用户的目标、选择合适的工具，并根据反馈调整下一步行动。'
  await page.route('**/api/docs/2', async route => {
    const response = await route.fetch()
    const json = await response.json()
    json.doc.title = title
    json.doc.abstract = abstract
    await route.fulfill({ response, json })
  })
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/articles/2')
  const heading = page.locator('.article-head h1')
  await expect(heading).toHaveText(title)
  const summary = page.locator('.article-head .article-abstract')
  await expect(summary).toHaveText(abstract)
  const lines = locator => locator.evaluate(el => Math.round(el.offsetHeight / parseFloat(getComputedStyle(el).lineHeight)))
  expect(await lines(heading)).toBe(1)
  expect(await lines(summary)).toBe(1)
  await page.setViewportSize({ width: 375, height: 812 })
  expect(await lines(heading)).toBeGreaterThan(1)
  expect(await lines(summary)).toBeGreaterThan(1)
  expect(await summary.evaluate(el => el.scrollWidth <= el.clientWidth && el.getBoundingClientRect().right <= innerWidth)).toBe(true)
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

test('上传进度区分浏览器与云端，取消后保留已添加附件', async ({ page }) => {
  await page.setExtraHTTPHeaders(loginHeadersWithIP('10.44.53.18'))
  await login(page)
  await page.goto('/write?attachments=1')
  const field = page.locator('.attachment-field')
  await page.locator('.editor-input').fill('上传期间保留正文')
  const input = field.locator('input[type=file]')
  const upload = field.getByRole('button', { name: '上传文件' })
  const cancel = field.getByRole('button', { name: '取消上传' })
  const bar = field.getByRole('progressbar')
  const session = await page.context().newCDPSession(page)
  const throttle = uploadThroughput => session.send('Network.emulateNetworkConditions', {
    offline: false, latency: 0, downloadThroughput: -1, uploadThroughput
  })
  await session.send('Network.enable')
  await throttle(512 * 1024)
  const file = { name: 'first.pdf', mimeType: 'application/pdf', buffer: Buffer.alloc(2 << 20, 65) }
  await input.setInputFiles(file)
  await expect(upload).toBeDisabled()
  await expect(bar).toHaveAccessibleName('上传到服务器')
  await expect.poll(async () => Number(await bar.getAttribute('aria-valuenow'))).toBeGreaterThan(0)
  await throttle(-1)
  await expect(field.locator('.attachment-editor-row')).toContainText('first.pdf')
  let id
  let finish
  const pending = new Promise(resolve => { finish = resolve })
  await page.route('**/api/attachments', async route => {
    id = route.request().headers()['x-upload-id']
    await pending
    await route.abort().catch(() => {})
  })
  try {
    await input.setInputFiles({ ...file, name: 'second.pdf' })
    await expect.poll(() => id).toBeTruthy()
    await page.evaluate(id => window.dispatchEvent(new CustomEvent('folio:ws', {
      detail: { type: 'attachment.progress', id, total: 100, sent: 43 }
    })), id)
    await expect(bar).toHaveAccessibleName('保存到云端')
    await expect(bar).toHaveAttribute('aria-valuenow', '43')
    await page.keyboard.press('Control+s')
    await expect(page.getByText('附件仍在上传，请等待完成或取消上传后再保存')).toBeVisible()
    await cancel.focus()
    await cancel.press('Enter')
    await expect(upload).toBeFocused()
    await expect(upload).toBeEnabled()
    await expect(field.locator('.attachment-editor-row')).toHaveCount(1)
    await expect(field).toContainText('first.pdf')
    await expect(page.locator('.editor-input')).toHaveValue('上传期间保留正文')
    await expect(bar).toHaveCount(0)
  } finally {
    finish()
  }
})
