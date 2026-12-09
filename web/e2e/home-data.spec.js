import { expect, test } from '@playwright/test'

// 首屏数据（/api/site）只能打一发：它既是页脚/品牌的数据源，也是首页与关于页的数据源。
// 首访走 Go 直出的 boot（0 次请求）；SPA 内导航回首页或直达 /about 时，
// App.loadSite 与路由组件的请求会命中同一轮去重，恰好 1 次。
test.describe('首屏数据请求去重', () => {
  test('首访走 boot 不发 /api/site，SPA 回访恰好 1 次', async ({ page }) => {
    const hits = []
    page.on('request', (req) => {
      if (req.url().includes('/api/site') && !req.url().includes('/api/site/features')) hits.push(req.url())
    })

    // ① 首访：Go 直出 hero + 注入 boot，不应再请求 /api/site。
    await page.goto('/')
    await expect(page.locator('.hero-feature h2')).not.toBeEmpty()
    await expect(page.locator('#folio-boot')).toHaveCount(1)
    expect(hits).toHaveLength(0)

    // ② 离开首页再回来：无 boot，走 fetch 兜底，恰好一发。
    await page.locator('.primary-nav .nav-link', { hasText: '文章' }).click()
    await expect(page.locator('.page')).toBeVisible()
    const before = hits.length

    await page.locator('header .brand').click()
    await expect(page.locator('.home-page .hero-feature h2')).not.toBeEmpty()
    // 等首页模块全部渲染完，确认真实只发一次。
    // 用 poll 等网络请求登记（转场让组件挂载与请求登记有细微时序，同步断言会误判），
    // 稳定下来的计数若变多仍会失败，仍能抓住重复请求回归。
    await expect(page.locator('.home-page .section').first()).toBeVisible()
    await expect.poll(() => hits.length - before, { timeout: 3000 }).toBe(1)
    // 稳定后再观察一小段，确认没有迟到的第二发（去重窗口内不应重复请求）。
    await page.waitForTimeout(800)
    expect(hits.length - before).toBe(1)
  })

  test('直达关于页时 /api/site 只有一发', async ({ page }) => {
    const hits = []
    page.on('request', (req) => {
      if (req.url().includes('/api/site') && !req.url().includes('/api/site/features')) hits.push(req.url())
    })
    await page.goto('/about')
    await expect(page.locator('.about-person h1')).not.toBeEmpty()
    await expect(page.locator('.about-work').first()).toBeVisible()
    expect(hits).toHaveLength(1)
  })
})
