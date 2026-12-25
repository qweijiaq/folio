import { expect, test } from '@playwright/test'

const promptText = 'Summarize what you inspected, then explain how you checked it.'
const content = [
  '## 开篇导读', '**《Test Book》全景精读：技术写作**', '- 原书：Test Book\n- 作者：A\n- 出版：2024',
  '## 1.2 第一节',
  '> [!TIP]\n> **补充理解**：\n>\n> ```text\n> ' + promptText + '\n> ```\n>\n> 检查结果。',
  '```python\nprint("hello")\n```', '^^[参数 `hello` 正常。]^^',
  '| | 蔬菜 | 水果 | 谷物和面粉 | 蛋白质 | 脂肪 | 甜食 | 饮料 |\n|---|---|---|---|---|---|---|---|\n| 甲 | 菠菜 | 苹果 | 燕麦 | 鸡蛋 | 坚果 | 蜂蜜 | 茶 |',
  '| 指令 | 操作 |\n|---|---|\n| `Instruct` | 给出指令 |'
].join('\n\n')

test('阅读中提示词可收起、复制，宽表提供键盘滚动，旁批和章节链接可用', async ({ page, context, request }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write'])
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.setViewportSize({ width: 390, height: 844 })
  const { items } = await (await request.get('/api/docs?kind=article&pageSize=1')).json()
  const id = items[0].id
  await page.route('**/api/docs/' + id, async route => {
    const response = await route.fetch()
    const json = await response.json()
    Object.assign(json.doc, { title: '《Test Book》全景精读：技术写作', content })
    await route.fulfill({ response, json })
  })
  await page.goto('/articles/' + id)
  const sheet = page.locator('.article-body .prose')
  const tip = sheet.locator('.md-alert')
  await expect(tip.locator('.md-alert-title')).toHaveText('补充理解')
  await expect(tip).toHaveCSS('background-color', 'rgba(0, 0, 0, 0)')
  const toggle = tip.locator('.code-toggle')
  await toggle.press('Enter')
  await expect(tip.locator('pre')).toBeHidden()
  await toggle.press('Space')
  await expect(tip.locator('pre')).toBeVisible()
  await tip.locator('.code-copy').click()
  await expect(tip.locator('.code-copy')).toHaveText('已复制')
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(promptText + '\n')
  const note = sheet.locator('.annotation-ref')
  await note.click()
  await expect(page.locator('.md-note-preview p')).toHaveText('参数 hello 正常。')
  // 进入视口后延迟到达的滚动事件不应收起刚打开的旁批。
  await page.evaluate(() => document.dispatchEvent(new Event('scroll')))
  await expect(note).toHaveAttribute('aria-expanded', 'true', { timeout: 1000 })
  await page.evaluate(() => window.scrollBy(0, window.scrollY > 50 ? -40 : 40))
  await expect(note).toHaveAttribute('aria-expanded', 'false')
  await note.press('Enter')
  await expect(page.locator('.md-note-preview')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(note).toBeFocused()
  const section = sheet.locator('h2 .heading-anchor').last()
  await section.press('Enter')
  await expect(page).toHaveURL(/#sec-1-2-/)
  await expect(section.locator('svg')).toBeVisible()

  for (const width of [390, 1440]) {
    await page.setViewportSize({ width, height: 844 })
    const table = sheet.locator('table').first()
    await expect(table).toHaveAttribute('tabindex', '0')
    await expect(sheet.locator('table').last()).not.toHaveAttribute('tabindex', '0')
    await table.evaluate(t => { t.scrollLeft = 0 })
    await expect(table).toHaveAttribute('data-more-columns', '')
    const col = table.locator('td').first()
    const start = (await col.boundingBox()).x
    await table.press('ArrowRight')
    await expect.poll(() => table.evaluate(t => t.scrollLeft)).toBeGreaterThan(0)
    await table.evaluate(t => { t.scrollLeft = t.scrollWidth })
    await expect(table).not.toHaveAttribute('data-more-columns', '')
    expect((await col.boundingBox()).x).toBeCloseTo(start, 0)
    expect(await sheet.evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true)
  }
})
