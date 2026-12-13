import { expect, test } from '@playwright/test'
import { apiLogin, authHeader, loginHeadersWithIP } from './helpers'

// 首屏直出：JS 完全禁用时，/ 也要能看到标语、门面插画与三个出口按钮。
// 门面改版：不再直出身份行/简介/文章列表，旧模块不得回潮。
test.describe('首页门面直出', () => {
  test.use({ javaScriptEnabled: false })

  test('禁用 JS 仍可见标语、插画与出口按钮', async ({ page, request }) => {
    // GitHub 按钮由 owner.github 驱动：先通过后台接口写入再验证。
    const token = await apiLogin(request, 'weijia', loginHeadersWithIP('10.9.5.1'))
    const current = await (await request.get('/api/admin/settings', { headers: authHeader(token) })).json()
    const base = current.settings || {}
    const saved = await request.put('/api/admin/settings', {
      headers: authHeader(token),
      data: {
        siteName: base.siteName || '知微',
        siteDesc: base.siteDesc || '',
        siteOwner: base.siteOwner || 'weijia',
        ownerGithub: 'https://github.com/qweijiaq',
        ownerSince: 2021
      }
    })
    expect(saved.ok()).toBeTruthy()

    try {
      await page.goto('/')

      await expect(page.locator('.hero-inner h1')).toBeVisible()
      await expect(page.locator('.home-art')).toBeVisible()

      // 三个出口：开始阅读 / 查看文档 / GitHub（导流按钮）。
      await expect(page.locator('.hero-actions a[href="/articles"]')).toContainText('开始阅读')
      await expect(page.locator('.hero-actions a[href="/docs"]')).toContainText('查看文档')
      await expect(page.locator('.hero-actions a[href="https://github.com/qweijiaq"]')).toContainText('GitHub')

      // 已下线模块不得回潮：eyebrow、身份行、简介、统计、置顶大卡、文章列表。
      await expect(page.locator('.eyebrow, .hero-identity, .hero-lede, .hero-stats, .hero-feature, .doc-grid')).toHaveCount(0)

      const boot = page.locator('#folio-boot')
      await expect(boot).toHaveCount(1)
      await expect(boot).toHaveAttribute('type', 'application/json')

      // 非首页路由必须保持原始 index：骨架与引导数据都只能出现在 /。
      await page.goto('/docs')
      await expect(page.locator('#folio-boot')).toHaveCount(0)
      await expect(page.locator('.hero-inner')).toHaveCount(0)
    } finally {
      await request.put('/api/admin/settings', {
        headers: authHeader(token),
        data: {
          siteName: base.siteName || '知微',
          siteDesc: base.siteDesc || '',
          siteOwner: base.siteOwner || 'weijia',
          ownerGithub: '',
          ownerSince: 0
        }
      })
    }
  })
})

// JS 环境：门面是静态的——不渲染任何列表，桌面一屏不滚动。
test.describe('首页门面（JS）', () => {
  test('一屏门面，无内容列表与旧模块', async ({ page }) => {
    await page.goto('/')
    await expect(page.locator('.hero-inner h1')).toBeVisible()
    await expect(page.locator('.doc-grid, .curated-item, .home-projects, .hero-stats, .home-split')).toHaveCount(0)
    // 桌面单屏：页面不产生滚动。
    const scrollable = await page.evaluate(() => document.documentElement.scrollHeight > window.innerHeight + 4)
    expect(scrollable, '首页在桌面视口内不应可滚动').toBe(false)
  })
})

test('减少动态效果时可用键盘从首页进入文章并返回', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.goto('/')
  await expect(page.locator('.art-skiff')).toHaveCSS('animation-name', 'none')
  await page.locator('.hero-actions a[href="/articles"]').press('Enter')
  await page.locator('.doc-card').first().press('Enter')
  await expect(page.locator('.article-head h1')).toBeVisible()
  await page.goBack()
  await expect(page.locator('.doc-card').first()).toBeVisible()
})
