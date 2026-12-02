import { expect, test } from '@playwright/test'

// 首屏直出：JS 完全禁用时，/ 也要能看到 hero 文案、置顶文章标题与引导数据块。
// 这条用例是 T2 的核心验收——它只能因为「Go 渲染了 HTML」而通过。
test.describe('首页首屏直出', () => {
  test.use({ javaScriptEnabled: false })

  test('禁用 JS 仍可见 hero 与置顶文章，且只有 / 注入骨架', async ({ page }) => {
    await page.goto('/')

    await expect(page.locator('.hero-copy h1')).toBeVisible()
    await expect(page.locator('.eyebrow').first()).toContainText('一个人的知识花园')
    await expect(page.locator('.hero-stats dt').first()).toContainText('文章')

    const feature = page.locator('.hero-feature')
    await expect(feature).toBeVisible()
    await expect(feature.locator('h2')).not.toBeEmpty()

    const boot = page.locator('#folio-boot')
    await expect(boot).toHaveCount(1)
    await expect(boot).toHaveAttribute('type', 'application/json')

    // 非首页路由必须保持原始 index：骨架与引导数据都只能出现在 /。
    await page.goto('/docs')
    await expect(page.locator('#folio-boot')).toHaveCount(0)
    await expect(page.locator('.hero-copy')).toHaveCount(0)
  })
})
