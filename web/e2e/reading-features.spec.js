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

test('知识库从正文直接翻页和评论，切换文档也不请求推荐', async ({ page }) => {
  const recommendations = []
  page.on('request', req => {
    if (/^\/api\/docs\/\d+\/related$/.test(new URL(req.url()).pathname)) recommendations.push(req.url())
  })
  await page.goto('/docs')
  const active = page.locator('.doc-tree-row.active .tree-link')
  const first = await active.getAttribute('href')
  const checkDoc = async () => {
    await expect(page.locator('.docs-article .prose')).toBeVisible()
    await expect(page.locator('.docs-pager')).toBeVisible()
    await expect(page.locator('.docs-article #comments')).toBeVisible()
    await expect(page.getByRole('heading', { name: '相关阅读' })).toHaveCount(0)
    await expect(page.locator('.related-docs-section')).toHaveCount(0)
  }
  await checkDoc()
  await page.locator('.pager-link--right').click()
  await expect(active).not.toHaveAttribute('href', first)
  await checkDoc()
  expect(recommendations).toEqual([])
})

test('文章只在署名处链接作者，文末直接衔接翻页和评论', async ({ page }) => {
  await page.goto('/articles/4')
  const author = page.locator('.article-head .byline-author')
  await expect(author).toBeVisible()
  await expect(author).toHaveAttribute('href', /^\/u\//)
  await expect(page.locator('.author-card')).toHaveCount(0)
  await expect(page.locator('.article-body > .prose-sheet + .article-pager')).toBeVisible()
  await expect(page.locator('.article-body > .article-back-row + #comments')).toBeVisible()
  const href = await author.getAttribute('href')
  await author.click()
  await expect(page).toHaveURL(new RegExp(href + '$'))
})

test('宽屏合集、正文和本页目录各占一栏，手机只显示一次合集位置', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/articles/4')
  const rail = page.getByRole('navigation', { name: '合集篇目' })
  await expect(rail.locator('[aria-current=page]')).toBeVisible()
  await expect(page.locator('.article-series-note')).toHaveCount(0)
  const [left, title, body, toc, tools] = await Promise.all(
    ['.series-rail', '.reader-head h1', '.article-body .prose', '.aside-toc', '.sheet-actions']
      .map(selector => page.locator(selector).boundingBox())
  )
  expect(left.x + left.width).toBeLessThan(body.x)
  expect(body.x).toBeCloseTo(title.x, 0)
  expect(body.x + body.width).toBeLessThan(toc.x)
  expect(toc.y + toc.height).toBeLessThan(tools.y)
  await page.setViewportSize({ width: 375, height: 812 })
  await expect(rail).toHaveCount(0)
  await expect(page.locator('.article-series-note a')).toBeVisible()
  await expect(page.locator('.sheet-actions')).toHaveCount(1)
  await expect(page.locator('.sheet-actions')).toBeVisible()
  await expect(page.locator('.article-body .prose')).toBeInViewport()
})
