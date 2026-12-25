import { test, expect } from '@playwright/test'

test.use({ reducedMotion: 'reduce' })

test('合集翻页和侧栏共用顺序，首尾不会跳出合集', async ({ page, request }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  const { items } = await (await request.get('/api/series/1')).json()
  const href = i => '/articles/' + items[i].id
  await page.goto(href(1))
  const rail = page.locator('.series-rail-entry')
  await expect(rail).toHaveCount(items.length)
  await expect(rail.nth(1)).toHaveAttribute('aria-current', 'page')
  const links = page.locator('.article-pager a')
  await expect(links.first()).toHaveAttribute('href', href(0))
  await expect(links.last()).toHaveAttribute('href', href(2))
  await links.first().click()
  await expect(page).toHaveURL(href(0))
  await expect(links).toHaveCount(1)
  await expect(links).toHaveAttribute('href', href(1))
  await page.goto(href(items.length - 1))
  await expect(links).toHaveCount(1)
  await expect(links).toHaveAttribute('href', href(items.length - 2))
})

test('独立文章仍按发布时间翻页', async ({ page, request }) => {
  const { items } = await (await request.get('/api/docs?kind=article&pageSize=50')).json()
  const id = items.find(item => !item.seriesID).id
  const { prev, next } = await (await request.get('/api/docs/' + id + '/neighbors')).json()
  await page.goto('/articles/' + id)
  const links = page.locator('.article-pager a')
  const neighbors = [prev, next].filter(Boolean)
  await expect(links).toHaveCount(neighbors.length)
  for (const [i, item] of neighbors.entries()) {
    await expect(links.nth(i)).toHaveAttribute('href', '/articles/' + item.id)
  }
})

test('窄屏从题头和目录切换篇目，支持键盘关闭与回焦，清单只请求一次', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 680 })
  const loads = []
  page.on('request', req => { if (req.url().includes('/api/series/')) loads.push(req.url()) })
  await page.goto('/articles/1')
  const button = page.getByRole('button', { name: '打开合集篇目' })
  await button.press('Enter')
  const panel = page.getByRole('dialog', { name: '目录' })
  const current = panel.locator('[aria-current="page"]')
  await expect(current).toHaveAttribute('href', '/articles/1')
  await expect(current).toBeInViewport()
  await expect(button).toHaveAttribute('aria-expanded', 'true')
  await page.keyboard.press('Escape')
  await expect(button).toBeFocused()
  await page.getByRole('button', { name: '打开目录' }).click()
  await expect(panel.getByRole('button', { name: '本页目录' })).toHaveAttribute('aria-pressed', 'true')
  await expect(panel.locator('.toc a').first()).toBeVisible()
  await panel.getByRole('button', { name: '合集篇目' }).click()
  await expect(current).toBeVisible()
  expect(loads).toHaveLength(1)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(320)
  const target = panel.locator('.series-rail-entry').last()
  const url = await target.getAttribute('href')
  await target.click()
  await expect(page).toHaveURL(url)
  await expect(panel).toHaveCount(0)
  await expect(page.locator('body')).not.toHaveCSS('overflow', 'hidden')
})

test('标签列表进入文章、切篇、返回，保留筛选与滚动位置', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 600 })
  await page.goto('/articles?tag=' + encodeURIComponent('设计'))
  const url = page.url()
  const card = page.locator('.doc-card[href="/articles/18"]')
  await card.evaluate(node => node.scrollIntoView({ block: 'center' }))
  const y = await page.evaluate(() => scrollY)
  expect(y).toBeGreaterThan(80)
  await card.click()
  await expect(page).toHaveURL('/articles/18')
  const pager = page.locator('.article-pager')
  await pager.scrollIntoViewIfNeeded()
  await pager.locator('.pager-link--right').click()
  await expect(page).toHaveURL('/articles/6')
  await page.locator('.article-back').click()
  await expect(page).toHaveURL(url)
  await expect(card).toBeInViewport()
  await expect.poll(() => page.evaluate(() => scrollY)).toBeCloseTo(y, 0)
})

for (const url of ['/articles/1', '/docs/8']) {
  test(url + ' 的进度在正文结束时完成，继续看评论不会改变进度', async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 490 })
    await page.goto(url)
    const prose = page.locator('.prose-sheet > .prose')
    const progress = page.locator('.reading-bar span')
    await expect(prose).toBeVisible()
    await expect(progress).toHaveAttribute('style', /scaleX\(0\)/)
    await prose.evaluate(el => scrollBy({ top: el.getBoundingClientRect().bottom - innerHeight + 1, behavior: 'instant' }))
    await expect(progress).toHaveAttribute('style', /scaleX\(1\)/)
    await page.evaluate(() => scrollTo(0, document.documentElement.scrollHeight))
    await expect(progress).toHaveAttribute('style', /scaleX\(1\)/)
    await page.evaluate(() => scrollTo(0, 0))
    await expect(progress).toHaveAttribute('style', /scaleX\(0\)/)
  })
}

for (const motion of ['reduce', 'no-preference']) {
  test(motion + ' 调整字号和行宽停留在同一节，字号到达上限后禁用', async ({ page }) => {
    await page.emulateMedia({ reducedMotion: motion })
    await page.setViewportSize({ width: 1480, height: 760 })
    await page.goto('/articles/1')
    const heading = page.locator('.article-body .prose h2').last()
    await page.locator('.aside-toc .toc a').last().click()
    await expect(heading).toBeInViewport()
    await heading.evaluate(node => window.scrollBy({ top: node.getBoundingClientRect().top - 135, behavior: 'instant' }))
    await expect.poll(async () => Math.abs((await heading.boundingBox()).y - 135)).toBeLessThan(2)
    const larger = page.getByRole('button', { name: '增大字号' })
    const width = page.getByRole('button', { name: /行宽/ })
    for (const control of [larger, larger, width, width]) {
      await control.click()
      await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))))
      await expect.poll(async () => Math.abs((await heading.boundingBox()).y - 135)).toBeLessThan(7)
    }
    await expect(larger).toBeDisabled()
    await expect(page.locator('.reading-tools-size')).toHaveText('21')
  })
}

test('小屏阅读时回顶按钮不遮正文，出现前后顶栏操作不移位', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 600 })
  await page.goto('/articles/1')
  const directory = page.getByRole('button', { name: '打开目录' })
  const top = page.getByRole('button', { name: '回到顶部' })
  for (const width of [320, 381, 390, 414]) {
    await page.setViewportSize({ width, height: 600 })
    await expect(top).toHaveCount(0)
    const x = (await directory.boundingBox()).x
    await page.evaluate(() => scrollTo(0, document.documentElement.scrollHeight))
    await expect(page.locator('.site-header .reader-top')).toBeVisible()
    await expect(page.locator('.back-to-top')).toHaveCount(0)
    // 入场第一帧有 scale(.92)，等到实际触控区域展开再检验位置。
    await expect.poll(async () => (await top.boundingBox()).width).toBeGreaterThanOrEqual(32)
    const bounds = await top.boundingBox()
    expect(bounds.x + bounds.width).toBeLessThan(x)
    await expect.poll(async () => (await directory.boundingBox()).x).toBeCloseTo(x, 0)
    await top.click()
    await expect.poll(() => page.evaluate(() => window.scrollY)).toBe(0)
  }
})
