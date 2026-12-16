import { expect, test } from '@playwright/test'

test('article page keeps RSS without collecting email', async ({ page, request }) => {
  const res = await request.get('/api/docs?kind=article&pageSize=1')
  const items = (await res.json()).items || []
  expect(items.length, '库里需要至少一篇文章').toBeGreaterThan(0)

  await page.goto(`/articles/${items[0].id}`)
  await expect(page.locator('.article-back')).toBeVisible()
  await expect(page.locator('a.article-subscribe')).toHaveCount(0)
  await expect(page.locator('.site-footer a[href="/feed.xml"]')).toHaveCount(1)
  await expect(page.locator('.subscribe-box')).toHaveCount(0)
})

test('series page shows reading progress and a continue action', async ({ page, request }) => {
  const res = await request.get('/api/series')
  const series = (await res.json()).items || []
  test.skip(series.length === 0, '演示库没有合集')

  await page.goto(`/series/${series[0].id}`)
  const progress = page.locator('.series-progress')
  await expect(progress).toBeVisible()
  await expect(progress.locator('.series-progress-label')).toContainText(/已读 \d+ \/ \d+/)
  await expect(progress.getByRole('progressbar')).toBeVisible()
  await progress.locator('.series-progress-cta').click()
  await page.waitForURL('**/articles/**')
})

test('文章页不再请求推荐或公开收藏总数', async ({ page, request }) => {
  const article = (await (await request.get('/api/docs?kind=article&pageSize=1')).json()).items[0]
  expect(article).not.toHaveProperty('favoriteCount')
  const requests = []
  page.on('request', req => { if (req.url().includes('/related')) requests.push(req.url()) })
  await page.goto(`/articles/${article.id}`)
  await expect(page.locator('.article-back')).toBeVisible()
  await expect(page.locator('.related-docs-section')).toHaveCount(0)
  expect(requests).toEqual([])
  expect((await request.get(`/api/docs/${article.id}/related`)).status()).toBe(404)
})

test('文章旧筛选链接跳转到搜索和公开主页', async ({ page }) => {
  await page.goto('/articles?q=Go')
  await expect(page).toHaveURL(/\/search\?q=Go$/)
  await expect(page.locator('.search-form input')).toHaveValue('Go')
  await page.goto('/articles?author=weijia')
  await expect(page).toHaveURL(/\/u\/weijia$/)
  await expect(page.locator('.profile-body')).toBeVisible()
})

test('移动首页直接展示项目，进入头条后可返回', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 740 })
  await page.goto('/')
  await expect(page.locator('#projects h2')).toBeVisible()
  await expect(page.locator('.project-row').first()).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  await page.locator('.frontpage-lead').click()
  await expect(page.locator('.article-head h1')).toBeVisible()
  await page.goBack()
  await expect(page.locator('.frontpage-lead-title')).toBeInViewport()
})
