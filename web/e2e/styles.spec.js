import { expect, test } from '@playwright/test'
import { apiLogin, authHeader, loginHeadersWithIP } from './helpers'

test('文章冷启动：黑白主题的代码保留语法色与正文对比度', async ({ page, request }) => {
  const headers = authHeader(await apiLogin(request, 'weijia', loginHeadersWithIP('10.41.10.12')))
  const content = [
    '```js',
    '// 记录印刷批次',
    'function printEdition(name) {',
    '  const edition = 12',
    '  return name + " · " + edition',
    '}',
    '```'
  ].join('\n')
  const res = await request.post('/api/docs', {
    headers, data: { title: '代码排印示例', kind: 'article', status: 'published', content }
  })
  expect(res.ok()).toBeTruthy()
  const { doc } = await res.json()
  try {
    for (const theme of ['light', 'dark']) {
      await page.goto('/articles/' + doc.id)
      await page.evaluate(value => localStorage.setItem('folio.theme', value), theme)
      await page.reload()
      await expect(page.locator('html')).toHaveAttribute('data-theme', theme)
      const block = page.locator('.prose pre.hljs').first()
      await expect(block.locator('.hljs-string')).toBeVisible()
      const { background, colors, contrasts } = await block.evaluate(el => {
        const luminance = rgb => rgb.match(/\d+/g).slice(0, 3).reduce((total, channel, index) => {
          const c = Number(channel) / 255
          return total + [0.2126, 0.7152, 0.0722][index] * (c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4)
        }, 0)
        const background = getComputedStyle(el).backgroundColor
        const bg = luminance(background)
        const colors = ['comment', 'keyword', 'title', 'number', 'string'].map(name =>
          getComputedStyle(el.querySelector('.hljs-' + name)).color)
        const contrasts = colors.map(luminance).map(fg => (Math.max(fg, bg) + 0.05) / (Math.min(fg, bg) + 0.05))
        return { background, colors, contrasts }
      })
      expect(background).not.toBe('rgb(255, 255, 255)')
      expect(new Set(colors).size).toBe(5)
      expect(Math.min(...contrasts)).toBeGreaterThanOrEqual(4.5)
      if (process.env.FOLIO_CODE_PREVIEW) await page.locator('.code-block').first().screenshot({ path: '/tmp/folio-code-' + theme + '.png' })
    }
  } finally {
    await request.delete('/api/docs/' + doc.id, { headers })
  }
})
