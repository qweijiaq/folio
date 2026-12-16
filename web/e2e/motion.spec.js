import { expect, test } from '@playwright/test'

test('切换路由时正文不会消失或整页透明', async ({ page }) => {
  await page.goto('/articles')
  await expect(page.locator('.doc-card').first()).toBeVisible()
  await page.evaluate(() => {
    window.fadedFrames = 0
    function sample() {
      const view = document.querySelector('main > .page')
      if (!view || Number(getComputedStyle(view).opacity) < 0.9) window.fadedFrames++
      if (!view?.matches('.docs-page')) requestAnimationFrame(sample)
    }
    sample()
  })
  await page.locator('.primary-nav a[href="/docs"]').click()
  await expect(page.locator('.docs-page .doc-card').first()).toBeVisible()
  expect(await page.evaluate(() => window.fadedFrames)).toBe(0)
})

test('移动端菜单覆盖正文，开关不推动原页面', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 760 })
  await page.goto('/articles')
  await expect(page.locator('.doc-card').first()).toBeVisible()
  const rect = () => page.locator('main').evaluate(el => el.getBoundingClientRect().top)
  const before = await rect()
  await page.locator('.mobile-toggle').click()
  await expect(page.locator('.mobile-nav')).toBeVisible()
  expect(await rect()).toBe(before)
  await page.keyboard.press('Escape')
  await expect(page.locator('.mobile-nav')).toHaveCount(0)
  expect(await rect()).toBe(before)
})

test('快速搜索保持高度，关闭后还原焦点和滚动位置', async ({ page }) => {
  await page.goto('/articles')
  await expect(page.locator('.doc-card').first()).toBeVisible()
  const top = await page.evaluate(() => {
    window.scrollTo(0, 220)
    return window.scrollY
  })
  const trigger = page.locator('button[aria-label="搜索"]')
  await trigger.click()
  const panel = page.locator('.quick-search')
  const input = panel.getByRole('textbox')
  await expect(input).toBeFocused()
  const before = await panel.boundingBox()
  for (const text of ['CSS', 'zzzzxyz']) {
    await input.fill(text)
    await expect(panel.locator('.command-list')).toHaveAttribute('aria-busy', 'false')
    expect(await panel.boundingBox()).toEqual(before)
  }
  await input.press('Escape')
  await expect(panel).toHaveCount(0)
  await expect(trigger).toBeFocused()
  expect(await page.evaluate(() => window.scrollY)).toBe(top)
})

test('筛选文章时保留旧卡片直到新结果可用', async ({ page }) => {
  await page.goto('/articles')
  const cards = page.locator('.doc-card:not(.doc-card--skeleton)')
  await expect(cards.first()).toBeVisible()
  const title = await cards.first().innerText()
  let release
  const gate = new Promise(resolve => { release = resolve })
  await page.route('**/api/docs?*', async route => {
    await gate
    await route.continue()
  })
  await page.getByRole('button', {name:'更多筛选'}).click()
  await page.locator('.filter-tags .tag').nth(1).click()
  try {
    await expect(page.locator('.doc-grid')).toHaveAttribute('aria-busy', 'true')
    expect(await cards.first().innerText()).toBe(title)
  } finally {
    release()
  }
  await expect(page.locator('.doc-grid')).toHaveAttribute('aria-busy', 'false')
})

test('快捷搜索和搜索页忽略旧记录，访问内容后不再追加历史', async ({ page }) => {
  await page.goto('/articles')
  await page.evaluate(() => {
    localStorage.setItem('folio.recentVisits', JSON.stringify([{ title: '旧访问记录', path: '/articles/2' }]))
    localStorage.setItem('folio.search.history.anon', JSON.stringify(['旧搜索词']))
  })
  await page.goto('/articles/1')
  await expect(page.locator('.sheet-actions')).toBeVisible()
  await page.keyboard.press('/')
  const panel = page.locator('.quick-search')
  await expect(panel.getByRole('textbox')).toBeFocused()
  await expect(panel).not.toContainText(/最近打开|旧访问记录/)
  await page.keyboard.press('Escape')
  await page.goto('/search')
  await expect(page.locator('.search-form')).toBeVisible()
  await expect(page.locator('.search-page')).not.toContainText(/旧搜索词|热门标签|最近更新/)
  const input = page.locator('.search-form input')
  await input.fill('Go')
  await input.press('Enter')
  await expect(page.locator('.search-summary')).toContainText('Go')
  await expect(page.locator('.search-results .loading-line, .search-results .skeleton')).toHaveCount(0)
  expect(await page.evaluate(() => JSON.parse(localStorage.getItem('folio.search.history.anon')))).toEqual(['旧搜索词'])
  expect(await page.evaluate(() => JSON.parse(localStorage.getItem('folio.recentVisits')))).toHaveLength(1)
})
