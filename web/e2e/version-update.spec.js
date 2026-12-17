import { expect, test } from '@playwright/test'
import { login, loginHeadersWithIP } from './helpers'

async function editor(page, ip) {
  await page.setExtraHTTPHeaders(loginHeadersWithIP(ip))
  await login(page)
  await page.goto('/write')
  await expect(page.locator('.editor-input')).toBeVisible()
  await expect(page.locator('.update-notice')).toHaveCount(0)
}

async function release(page, entry = '/assets/index-new123.js') {
  await page.route('**/version.json', route => route.fulfill({ json: { entry } }), { times: 1 })
  const response = page.waitForResponse('**/version.json')
  await page.evaluate(() => window.dispatchEvent(new Event('online')))
  await response
}

test('版本来自实际入口，稍后只推迟当前版本，不自动刷新', async ({ page, request }) => {
  await page.goto('/')
  const { entry } = await (await request.get('/version.json')).json()
  await expect(page.locator('script[type=module][src^="/assets/index-"]')).toHaveAttribute('src', entry)
  await page.setViewportSize({ width: 375, height: 812 })
  await release(page)
  const notice = page.locator('.update-notice')
  await expect(notice).toBeVisible()
  await notice.getByText('稍后').press('Enter')
  await release(page)
  await expect(notice).toHaveCount(0)
  await release(page, '/assets/index-new456.js')
  await expect(notice).toBeVisible()
  const box = await notice.boundingBox()
  expect(box.x).toBeGreaterThanOrEqual(0)
  expect(box.x + box.width).toBeLessThanOrEqual(375)
  await Promise.all([page.waitForEvent('load'), notice.getByText('刷新页面').click()])
  await expect(notice).toHaveCount(0)
})

test('写作更新立即保护长稿、标题和最后一次输入，刷新后自动恢复', async ({ page }) => {
  await editor(page, '10.44.23.31')
  await page.locator('#editor-title').fill('写作中的长稿')
  await page.locator('.segmented button').filter({ hasText: '文档' }).first().click()
  const input = page.locator('.editor-input')
  const body = '写作内容。'.repeat(52000)
  await input.fill(body)
  await release(page)
  const button = page.getByRole('button', { name: '保护草稿并刷新' })
  await expect(button).toBeVisible()
  const last = body + '\n\n最后一段尚未定时保存'
  await input.fill(last)
  const dialogs = []
  page.on('dialog', async dialog => { dialogs.push(dialog.type()); await dialog.dismiss() })
  await Promise.all([page.waitForEvent('load'), button.click()])
  await expect(page.locator('#editor-title')).toHaveValue('写作中的长稿')
  expect(await input.inputValue()).toBe(last)
  await expect(page.locator('.segmented button.active').filter({ hasText: '文档' })).toBeVisible()
  expect(dialogs).toEqual([])
  await expect(page.getByText('恢复草稿', { exact: true })).toHaveCount(0)
  expect(await page.evaluate(() => Object.keys(sessionStorage).some(k => k.startsWith('folio.refresh:')))).toBe(false)
})

test('写作时备份失败或其他标签页已修改，不刷新也不覆盖草稿', async ({ page }) => {
  await editor(page, '10.44.23.32')
  await release(page)
  const input = page.locator('.editor-input')
  await input.fill('留在当前窗口')
  const button = page.getByRole('button', { name: '保护草稿并刷新' })
  await page.evaluate(() => {
    const original = Storage.prototype.setItem
    Storage.prototype.setItem = function (key, value) {
      if (key.startsWith('folio.refresh:')) {
        Storage.prototype.setItem = original
        throw new DOMException('空间不足', 'QuotaExceededError')
      }
      return original.call(this, key, value)
    }
  })
  await button.click()
  await expect(page.getByText(/无法安全备份/)).toBeVisible()
  await expect(input).toHaveValue('留在当前窗口')
  await expect(page.getByText(/无法安全备份/)).toHaveCount(0)
  const key = await page.evaluate(() => {
    // 其他窗口写入相同的本地草稿键。
    const key = Object.keys(localStorage).find(k => k.startsWith('folio.draft:'))
    localStorage.setItem(key, '另一窗口的草稿')
    return key
  })
  await button.click()
  await expect(page.getByText(/无法安全备份/)).toBeVisible()
  await expect(input).toHaveValue('留在当前窗口')
  expect(await page.evaluate(k => localStorage.getItem(k), key)).toBe('另一窗口的草稿')
})

test('另一个空白窗口不会清除正在写的草稿，待恢复时阻止更新', async ({ page, context }) => {
  await editor(page, '10.44.23.33')
  const other = await context.newPage()
  await other.goto('/write')
  await expect(other.locator('.editor-input')).toBeVisible()
  await page.locator('.editor-input').fill('保留跨窗口草稿')
  const saved = () => page.evaluate(() => Object.keys(localStorage).filter(k => k.startsWith('folio.draft:')).map(k => JSON.parse(localStorage.getItem(k)).content))
  await expect.poll(saved).toContain('保留跨窗口草稿')
  await other.clock.install()
  await other.clock.fastForward(3500)
  expect(await saved()).toContain('保留跨窗口草稿')
  await other.reload()
  await expect(other.getByText('恢复草稿', { exact: true })).toBeVisible()
  await release(other)
  await other.getByText('保护草稿并刷新').click()
  await expect(other.getByText('请先处理待恢复的本地草稿')).toBeVisible()
  await other.getByText('恢复草稿', { exact: true }).click()
  await expect(other.locator('.editor-input')).toHaveValue('保留跨窗口草稿')
})
