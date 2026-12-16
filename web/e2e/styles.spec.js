import { expect, test } from '@playwright/test'

async function firstArticlePath(request) {
  const res = await request.get('/api/docs?kind=article&pageSize=1')
  expect(res.ok()).toBeTruthy()
  const items = (await res.json()).items || []
  expect(items.length, '库里需要至少一篇文章来验证详情页样式').toBeGreaterThan(0)
  return `/articles/${items[0].id}`
}

test.describe('冷启动直接进文章详情，代码块样式完整', () => {
  test('dark 与 paper 主题的代码块不回落白底', async ({ page, request }) => {
    const path = await firstArticlePath(request)
    for (const theme of ['dark', 'paper']) {
      await page.addInitScript((t) => window.localStorage.setItem('folio.theme', t), theme)
      await page.goto(path)
      await expect(page.locator('h1').first()).toBeVisible()
      const codeBg = await page.evaluate(() => {
        const el = document.createElement('div')
        el.className = 'code-block'
        el.style.position = 'fixed'
        el.style.left = '-9999px'
        document.body.appendChild(el)
        const bg = getComputedStyle(el).backgroundColor
        el.remove()
        return bg
      })
      expect(codeBg, `${theme} 主题的 --code-bg 落回白底`).not.toBe('rgb(255, 255, 255)')
    }
  })
})
