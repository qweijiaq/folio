import { expect, test } from '@playwright/test'
import { apiLogin, authHeader, login, loginHeadersWithIP } from './helpers'

test('图表与公式按需加载，跟随主题并兼容正文 HTML', async ({ page, request }) => {
  const headers = authHeader(await apiLogin(request, 'weijia', loginHeadersWithIP('10.44.21.17')))
  const content = [
    '排版示例 <mark>相对论</mark>，行内公式 $E = mc^2$。',
    '$$\n\\int_0^1 x^2 \\mathrm{d}x = \\frac{1}{3}\n$$',
    '```mermaid\nflowchart LR\n A[采集] --> B[编辑] --> C[出版]\n```',
    '<figure><figcaption>图一　出版流程</figcaption></figure>',
    '```mermaid\nsequenceDiagram\n 读者->>编辑: 你好\n```',
    '```mermaid\ninvalid type\n```',
    '$\\unknownCommand{a}$'
  ].join('\n\n')
  const res = await request.post('/api/docs', {
    headers, data: { title: '图表与公式排印示例', kind: 'article', status: 'published', content }
  })
  expect(res.ok()).toBeTruthy()
  const { doc } = await res.json()
  try {
    const modules = []
    page.on('request', req => { if (/assets\/(diagram-|katex-)/i.test(req.url())) modules.push(req.url()) })
    await page.goto('/')
    await expect(page.locator('.frontpage-lead-title')).toBeVisible()
    expect(modules).toHaveLength(0)
    await page.goto('/articles/' + doc.id)
    const prose = page.locator('.prose').first()
    await expect(prose.locator('mark')).toHaveText('相对论')
    await expect(prose.locator('.katex')).toHaveCount(2)
    const diagrams = prose.locator('.folio-diagram img')
    await expect(diagrams).toHaveCount(2)
    await expect(prose.locator('.rich-error')).toHaveCount(2)
    const src = await diagrams.first().getAttribute('src')
    if (process.env.FOLIO_PROOF) await prose.screenshot({ path: '/tmp/folio-rich-light.png' })
    await page.locator('.theme-toggle').click()
    await expect(diagrams.first()).not.toHaveAttribute('src', src)
    await expect(prose.locator('[aria-busy=true]')).toHaveCount(0)
    if (process.env.FOLIO_PROOF) await prose.screenshot({ path: '/tmp/folio-rich-dark.png' })
    await diagrams.first().press('Enter')
    await expect(page.getByRole('dialog', { name: '图片预览' })).toBeVisible()
    await page.keyboard.press('Escape')
    await page.setViewportSize({width: 375, height: 812})
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(375)
  } finally {
    await request.delete('/api/docs/' + doc.id, { headers })
  }
})

test('编辑器可插入图表和公式并实时预览', async ({ page }) => {
  await page.setExtraHTTPHeaders(loginHeadersWithIP('10.44.21.18'))
  await login(page)
  await page.goto('/write')
  const toolbar = page.locator('.editor-toolbar')
  await toolbar.getByText('图表', {exact:true}).click()
  await toolbar.getByText('公式', {exact:true}).click()
  if (await toolbar.getByText('显示预览').isVisible()) await toolbar.getByText('显示预览').click()
  await expect(page.locator('.editor-preview .katex')).toBeVisible()
  await expect(page.locator('.editor-preview .folio-diagram img')).toBeVisible()
})
