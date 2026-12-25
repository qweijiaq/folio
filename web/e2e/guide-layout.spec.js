import { expect, test } from '@playwright/test'

const title = '《Building Software》全景精读：编写与测试'
const target = '4.2.1 验收记录'
const content = [
  '## 开篇导读', '**' + title + '**', '- 原书：*Building Software*\n- 作者：作者甲\n- 出版：2025',
  '<details><summary>展开代码：08_agent_with_tools_tracing_and_observation.py</summary>\n\n```python\nprint(1)\n```\n</details>',
  '| 字段 | 预期 | 运行环境 |\n| --- | --- | --- |\n| 示例 | 通过 | 本地 |',
  ...Array.from({ length: 8 }, (_, i) => [
    '## ' + i + '.2 练习',
    '### ' + i + '.2.1 ' + (i === 4 ? '验收记录' : '准备'), '正文内容。'.repeat(40),
    '### ' + i + '.2.2 总结', '补充说明。'.repeat(40)
  ].join('\n\n'))
].join('\n\n')

test.beforeEach(async ({ page, request }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  const { items } = await (await request.get('/api/docs?kind=article&pageSize=1')).json()
  const id = items[0].id
  await page.route('**/api/docs/' + id, async route => {
    const response = await route.fetch()
    const json = await response.json()
    Object.assign(json.doc, { title, content, abstract: '关于软件开发与测试。'.repeat(15) })
    await route.fulfill({ response, json })
  })
  await page.goto('/articles/' + id)
  await expect(page.locator('h1.book-title')).toHaveText(title)
})

async function checkJump(page, outline) {
  const search = outline.getByRole('button', { name: '查找章节' })
  await search.click()
  const input = outline.getByRole('textbox')
  await expect(input).toBeFocused()
  await input.fill('没有这章')
  await expect(outline.getByRole('status')).toBeVisible()
  await input.press('Escape')
  await expect(search).toBeFocused()
  await search.press('Enter')
  await input.fill('验收')
  await expect(outline.getByRole('link')).toHaveText(target)
  await input.press('Enter')
  await expect(page).toHaveURL(/#sec-4-2-1-/)
  const heading = page.locator('.prose h3').filter({ hasText: target })
  await expect(heading).toBeInViewport()
  await expect.poll(() => heading.evaluate(el => el.getBoundingClientRect().top)).toBeGreaterThan(54)
}

test('精读书目与可收起的摘要不重复，章节支持展开和键盘查找', async ({ page }) => {
  await expect(page.locator('.book-facts dt')).toHaveText(['原书', '作者', '出版'])
  await expect(page.locator('.article-body .prose')).not.toContainText(title)
  const summary = page.locator('#book-summary')
  await expect(summary).toBeHidden()
  await page.getByRole('button', { name: '内容摘要' }).press('Space')
  await expect(summary).toBeVisible()
  await page.getByRole('button', { name: '收起摘要' }).click()
  await expect(summary).toBeHidden()
  const outline = page.locator('.article-aside .chapter-outline')
  await expect(outline.locator('.outline-row')).toHaveCount(9)
  await outline.getByRole('button', { name: '展开4.2 练习' }).click()
  await expect(outline.getByText(target)).toBeVisible()
  await outline.getByRole('button', { name: '收起4.2 练习' }).click()
  await expect(outline.getByText(target)).toHaveCount(0)
  await checkJump(page, outline)
  await expect(outline.locator('[aria-current="location"]')).toHaveText(target)
})

test('窄屏文件名和宽表不撑开正文，目录查找和退出分开处理', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'no-preference' })
  await page.setViewportSize({ width: 320, height: 760 })
  const body = page.locator('.article-body .prose')
  await expect(body.locator('.md-fold-toggle')).toBeVisible()
  expect(await body.evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true)
  await body.locator('.md-fold-toggle').click()
  await expect(body.locator('pre')).toBeVisible()
  expect(await body.evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true)
  await page.getByRole('button', { name: '打开目录' }).click()
  const drawer = page.locator('.toc-drawer')
  await checkJump(page, drawer.locator('.chapter-outline'))
  await expect(drawer).toBeHidden()
  // 跨越几十屏时，抽屉关闭后应已到目的地，避免途中图片懒加载使落点偏移。
  const top = await body.locator('h3').filter({ hasText: target }).evaluate(el => el.getBoundingClientRect().top)
  expect(top).toBeLessThan(150)
})
