import { expect, test } from '@playwright/test'
import { apiLogin, authHeader, loginHeadersWithIP } from './helpers'

test('移动批注、代码行和跨页章节双链', async ({page, request, context}) => {
  const headers = authHeader(await apiLogin(request, 'weijia', loginHeadersWithIP('10.42.32.22')))
  const ids = []
  async function create(kind, title, content) {
    const response = await request.post('/api/docs', { headers, data: { kind, title, content, status: 'published' } })
    expect(response.ok()).toBeTruthy()
    const {doc} = await response.json()
    ids.push(doc.id)
    return doc.id
  }
  const code = 'const pages = 12\nconst sheets = pages / 2\nconsole.log(sheets)\n'
  const text = '介绍。\n\n'.repeat(30)
  try {
    const title = '排版手册' + Date.now()
    const doc = await create('doc',title,'## 概述\n\n' + text + '## 纸张规格\n\n' + text)
    const article = await create('article','纸张与装订',[
      '页数是纸张数的两倍。普通编号 [1]。',
      '^^[这里按双面印刷计算。]',
      '```js title="print.js" {2-3}\n' + code + '```',
      '[[' + title + '#纸张规格|查阅纸张规格]]'
    ].join('\n\n'))
    await page.setViewportSize({width:1440,height:970})
    await page.goto('/articles/' + article)
    await expect(page.locator('.annotation-text')).toHaveText('这里按双面印刷计算。')
    const marker = page.locator('.annotation-ref')
    await expect(marker).toBeHidden()
    await expect(page.locator('.prose .cite')).toHaveCount(0)
    await expect(page.locator('.code-filename')).toHaveText('print.js')
    await expect(page.locator('.is-marked.code-line')).toHaveCount(2)
    await context.grantPermissions(['clipboard-read','clipboard-write'])
    await page.locator('.code-copy').click()
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(code)
    await page.setViewportSize({width:375,height:850})
    await expect(page.locator('.article-abstract')).not.toContainText('^^[')
    await marker.click()
    await expect(page.locator('.md-note-preview')).toContainText('双面印刷')
    if (process.env.FOLIO_PROOF) await page.screenshot({path:'/tmp/folio-mobile-note.png'})
    await page.getByRole('button',{name:'收起批注'}).click()
    await expect(marker).toBeFocused()
    await expect(page.locator('.md-note-preview')).toHaveCount(0)
    expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBeLessThanOrEqual(375)
    await page.locator('.theme-toggle').click()
    await marker.press('Enter')
    await expect(page.locator('.md-note-preview')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(marker).toBeFocused()
    if (process.env.FOLIO_PROOF) {
      await page.mouse.move(0,0)
      await page.waitForTimeout(350)
      await page.locator('.code-block').screenshot({path:'/tmp/folio-close-code.png'})
    }
    await page.getByRole('link',{name:'查阅纸张规格'}).click()
    await expect(page).toHaveURL(new RegExp('/docs/' + doc + '#sec-'))
    await expect(page.locator('#sec-纸张规格')).toBeInViewport()
    await page.reload()
    await expect(page.locator('#sec-纸张规格')).toBeInViewport()
    await page.goto('/articles/' + article)
    await page.goto('/docs/' + doc + '#h-2')
    await expect(page.locator('#sec-纸张规格')).toBeInViewport()
  } finally {
    for (const id of ids.reverse()) await request.delete('/api/docs/' + id, {headers})
  }
})

test('长代码标题保留全文，单行横向滚动时语言和操作固定', async ({ page }) => {
  const title = 'client.py（包装 list_tools 并返回 get_available_tools 的调用结果）'
  await page.route('**/api/docs/2', async route => {
    const response = await route.fetch()
    const json = await response.json()
    json.doc.content = '```python title="' + title + '"\npass\n```'
    await route.fulfill({ response, json })
  })
  await page.goto('/articles/2')
  const name = page.locator('.code-filename')
  const actions = page.locator('.code-actions')
  await expect(name).toHaveText(title)
  for (const width of [480, 320]) {
    await page.setViewportSize({width, height: 820})
    const before = await actions.boundingBox()
    expect(before.x + before.width).toBeLessThanOrEqual(width)
    expect(await name.evaluate(el => el.scrollWidth > el.clientWidth && el.scrollHeight === el.clientHeight)).toBe(true)
    if (process.env.FOLIO_PROOF) await page.locator('.code-head').screenshot({path: '/tmp/folio-head-' + width + '.png'})
    await name.press('ArrowRight')
    await expect.poll(() => name.evaluate(el => el.scrollLeft)).toBeGreaterThan(0)
    expect(await name.evaluate(el => {
      el.scrollLeft = el.scrollWidth
      return el.scrollLeft + el.clientWidth >= el.scrollWidth - 1
    })).toBe(true)
    expect((await actions.boundingBox()).x).toBe(before.x)
    await name.evaluate(el => { el.scrollLeft = 0 })
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
    await page.locator('.theme-toggle').click()
  }
  await page.locator('.code-toggle').click()
  await expect(page.locator('.code-toggle')).toHaveText('展开')
})
