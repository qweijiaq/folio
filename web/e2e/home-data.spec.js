import { expect, test } from '@playwright/test'

// /api/site 只打一发：首页门面走 Go 注入的 boot（0 次请求），
// 其余页面由 App.loadSite 兜底；store 是 loaded 单例，SPA 内导航不再重复请求。
test.describe('站点数据请求去重', () => {
  test('首访首页吃 boot，站内导航回首页也不请求', async ({ page }) => {
    const hits = []
    page.on('request', (req) => {
      if (req.url().includes('/api/site') && !req.url().includes('/api/site/features')) hits.push(req.url())
    })

    await page.goto('/')
    await expect(page.locator('.frontpage-lead-title')).toBeVisible()
    await expect(page.locator('#folio-boot')).toHaveCount(1)
    expect(hits).toHaveLength(0)

    // 离开首页再回来：boot 已被消费、store 已 loaded，全程零请求。
    await page.locator('.primary-nav .nav-link', { hasText: '文章' }).click()
    await expect(page.locator('.page')).toBeVisible()
    await page.locator('header .brand').click()
    await expect(page.locator('.home-page .frontpage-lead-title')).toBeVisible()
    await page.waitForTimeout(600)
    expect(hits).toHaveLength(0)
  })

  test('直达内页时 /api/site 只有一发', async ({ page }) => {
    const hits = []
    page.on('request', (req) => {
      if (req.url().includes('/api/site') && !req.url().includes('/api/site/features')) hits.push(req.url())
    })
    await page.goto('/docs')
    await expect(page.locator('.docs-page .doc-card-title').first()).toBeVisible()
    expect(hits).toHaveLength(1)
  })
})
