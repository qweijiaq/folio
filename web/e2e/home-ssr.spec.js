import { expect, test } from '@playwright/test'

test.describe('首页直出', () => {
  test.use({ javaScriptEnabled: false })
  test('不执行 JS 也能读到头条、近期文章和知识库', async ({ page, request }) => {
    const list = async kind => (await (await request.get('/api/docs?kind=' + kind)).json()).items
    const articles = await list('article')
    const docs = await list('doc')
    await page.goto('/')
    await expect(page.locator('.frontpage-lead-title')).toHaveText(articles[0].title)
    await expect(page.locator('.rail-item-title')).toHaveText(articles.slice(1, 5).map(a => a.title))
    await expect(page.locator('.doc-cell-title')).toHaveText(docs.slice(0, 6).map(d => d.title))
    await expect(page.locator('.primary-nav a')).toHaveText(['文章', '知识库'])
    await expect(page.locator('a[href="https://github.com/qweijiaq"]')).toBeVisible()
  })
})

for (const width of [375, 1440]) {
  test('首页刷新前后保持相同内容和位置 ' + width, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 })
    const requests = []
    page.on('request', req => {
      if (['/api/docs', '/api/projects'].includes(new URL(req.url()).pathname)) requests.push(req.url())
    })
    // 拦住入口脚本，直接测量同一次访问中接管前后的排版。
    let release
    const gate = new Promise(resolve => { release = resolve })
    await page.route('**/assets/index-*.js', async route => {
      await gate
      await route.continue()
    })
    await page.goto('/', { waitUntil: 'commit' })
    const blocks = page.locator('.brand-name, .frontpage-lead-title, .rail-item-title, .doc-cell-title, .project-row h3')
    const layout = () => blocks.evaluateAll(els => els.map(el => {
      const { x, y, width, height } = el.getBoundingClientRect()
      return [el.textContent.trim(), ...[x, y, width, height].map(Math.round)]
    }))
    await expect(page.locator('.frontpage-lead-title')).toBeVisible()
    await page.evaluate(() => document.fonts.ready)
    const before = await layout()
    release()
    await expect(page.locator('#app[data-v-app] .frontpage-lead')).toBeVisible()
    await expect(page.locator('.project-row').first()).toBeVisible()
    expect(await layout()).toEqual(before)
    expect(requests).toEqual([])
    await expect(page).toHaveTitle('FOLIO')
  })
}

test('减少动态效果时可用键盘从首页进入文章并返回', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.goto('/')
  await page.locator('#app[data-v-app] .frontpage-lead').press('Enter')
  await expect(page.locator('.article-head h1')).toBeVisible()
  await page.goBack()
  await expect(page.locator('.frontpage-lead-title')).toBeVisible()
})
