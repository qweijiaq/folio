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

test('写作预览能识别粘贴的 ReAct 图表，切换预览后保留最新内容', async ({ page, context }) => {
  await page.setExtraHTTPHeaders(loginHeadersWithIP('10.44.21.19'))
  await login(page)
  await page.goto('/write')
  const input = page.locator('.editor-input')
  const preview = page.locator('.editor-preview')
  const diagram = preview.getByAltText('行动反馈循环与 ReAct 三步')
  const source = [
    '```mermaid',
    'flowchart LR',
    '  accTitle: 行动反馈循环与 ReAct 三步',
    '  GOAL["用户任务"] --> REASON["推理 Reason：判断目标与当前状态"]',
    '  REASON --> ACT["行动 Act：结合环境调用工具或执行步骤"]',
    '  ACT --> OBSERVE["观察 Observe：收集工具结果与反馈"]',
    '  OBSERVE --> CHECK{"任务完成？"}',
    '  CHECK -->|"否：继续原路线或改道"| REASON',
    '  CHECK -->|"是"| DONE["把结果返回给用户"]',
    '```'
  ].join('\n')
  await context.grantPermissions(['clipboard-read', 'clipboard-write'])
  await page.evaluate(text => navigator.clipboard.writeText(text), source)
  await input.fill('')
  await input.press('ControlOrMeta+v')
  await expect(input).toHaveValue(source)
  await expect(diagram).toBeVisible()
  await expect(preview.locator('.code-block')).toHaveCount(0)
  await diagram.press('Enter')
  await expect(page.getByRole('dialog', { name: '图片预览' })).toBeVisible()
  if (process.env.FOLIO_PROOF) await page.locator('.image-lightbox-figure').screenshot({path: '/tmp/folio-react-proof.png', animations: 'disabled'})
  await page.keyboard.press('Escape')

  const latest = source.replace('mermaid', 'mermaid\u200b') + '\n\n<mark>公式</mark> $x^2$\n\n^^[作者说明]'
  await input.evaluate(async (el, value) => {
    const toggle = [...document.querySelectorAll('.preview-toggle')].find(b => b.textContent === '隐藏预览')
    const update = text => {
      el.value = text
      el.dispatchEvent(new Event('input', { bubbles: true }))
    }
    update('旧内容')
    await Promise.resolve()
    toggle.click()
    await Promise.resolve()
    update(value)
    await Promise.resolve()
    toggle.click()
  }, latest)
  // 等待旧实现的 160ms 防抖和渲染器 120ms 节流全部结束。
  await page.waitForTimeout(350)
  await expect(input).toHaveValue(latest)
  await expect(diagram).toBeVisible()
  await expect(preview.locator('mark')).toHaveText('公式')
  await expect(preview.locator('.katex')).toBeVisible()
  await preview.locator('.annotation-ref').click()
  await expect(page.locator('.md-note-preview.is-author')).toContainText('作者说明')
})
