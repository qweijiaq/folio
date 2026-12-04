import { expect, test } from '@playwright/test'
import { apiLogin, authHeader, loginHeadersWithIP } from './helpers'

// 首屏直出：JS 完全禁用时，/ 也要能看到身份行、hero 文案、置顶文章标题与引导数据块。
// 这条用例是 T2/T5 的核心验收——它只能因为「Go 渲染了 HTML」而通过。
test.describe('首页首屏直出', () => {
  test.use({ javaScriptEnabled: false })

  test('禁用 JS 仍可见身份行与 hero，且只有 / 注入骨架', async ({ page, request }) => {
    // 身份行由 site.owner.bio 驱动：先通过后台接口写入，再验证首屏直出。
    // /api/admin/settings 的站点名是整表单必填字段，所以先读回既有设置再合并提交。
    const token = await apiLogin(request, 'weijia', loginHeadersWithIP('10.9.5.1'))
    const current = await (await request.get('/api/admin/settings', { headers: authHeader(token) })).json()
    const base = current.settings || {}
    const bio = `端到端测试身份 ${Date.now()}`
    const saved = await request.put('/api/admin/settings', {
      headers: authHeader(token),
      data: {
        siteName: base.siteName || '知微',
        siteDesc: base.siteDesc || '',
        siteOwner: base.siteOwner || 'weijia',
        ownerBio: bio,
        ownerGithub: 'https://github.com/qweijiaq',
        ownerSince: 2021
      }
    })
    expect(saved.ok()).toBeTruthy()

    try {
      await page.goto('/')

      await expect(page.locator('.hero-copy h1')).toBeVisible()
      await expect(page.locator('.eyebrow').first()).toContainText('一个人的知识花园')
      // 身份层：bio 一旦配置，禁用 JS 的首屏也必须让人看到"这是谁"。
      await expect(page.locator('.hero-identity-text')).toContainText(bio)
      await expect(page.locator('.hero-identity-link', { hasText: 'GitHub' })).toHaveAttribute('href', 'https://github.com/qweijiaq')
      await expect(page.locator('.hero-stats dt').first()).toContainText('文章')
      await expect(page.locator('.hero-stats dt', { hasText: '开始于' })).toHaveCount(1)
      // 「开始于」采用后台填写的 ownerSince（2021），而不是最早文章年（demo 数据不足五年）。
      await expect(page.locator('.hero-stats dd').nth(3)).toHaveText('2021')
      // 「读者」统计项已下线：首页不再用人数充可信度。
      await expect(page.locator('.hero-stats dt', { hasText: '读者' })).toHaveCount(0)
      // 可信度层不止数字：禁 JS 也要看到「最近更新 X 天前」。
      await expect(page.locator('.hero-updated')).toContainText('最近更新')

      const feature = page.locator('.hero-feature')
      await expect(feature).toBeVisible()
      await expect(feature.locator('h2')).not.toBeEmpty()
      // 阅读时长随卡片直出（正文长度在装载阶段算好），与 JS 渲染同口径。
      await expect(feature.locator('.hero-feature-meta')).toContainText('分钟')

      const boot = page.locator('#folio-boot')
      await expect(boot).toHaveCount(1)
      await expect(boot).toHaveAttribute('type', 'application/json')

      // 非首页路由必须保持原始 index：骨架与引导数据都只能出现在 /。
      await page.goto('/docs')
      await expect(page.locator('#folio-boot')).toHaveCount(0)
      await expect(page.locator('.hero-copy')).toHaveCount(0)
    } finally {
      // 身份行断言依赖站点设置，失败也要把「关于我」清回空，避免污染后续 spec。
      await request.put('/api/admin/settings', {
        headers: authHeader(token),
        data: {
          siteName: base.siteName || '知微',
          siteDesc: base.siteDesc || '',
          siteOwner: base.siteOwner || 'weijia',
          ownerBio: '',
          ownerGithub: '',
          ownerSince: 0
        }
      })
    }
  })
})

// 分层叙事的 JS 渲染部分：curated / 项目 / CTA 都发生在水合之后，
// 所以必须放在 javaScriptEnabled 为真的独立 describe 里（test.use 会覆盖整块）。
test.describe('首页分层叙事（JS）', () => {
  test('渲染精选层与 CTA 收尾，社交模块下线', async ({ page }) => {
    await page.goto('/')
    await expect(page.locator('.hero-copy h1')).toBeVisible()
    await expect(page.locator('.home-page')).toBeVisible()

    // 精选层：demo 数据里必有文章，所以至少一篇；每篇都带一句推荐理由。
    const curated = page.locator('.curated-item')
    await expect(curated.first()).toBeVisible()
    await expect(curated.first().locator('.curated-reason')).not.toBeEmpty()
    // 置顶文章占据 hero，不应在精选层重复出现。
    const featureTitle = await page.locator('.hero-feature h2').first().textContent()
    if (featureTitle) {
      await expect(curated.filter({ hasText: featureTitle.trim() })).toHaveCount(0)
    }
    // 后端允许 curated 与 recent 重叠，去重发生在前端 dedupeRecent：
    // 若接线断了，同一篇会在「推荐先读」和「最近文章」各出现一次。
    const curatedTitles = await curated.locator('h3').allTextContents()
    const recentSection = page.locator('.section', { has: page.locator('h2', { hasText: '最近文章' }) })
    for (const title of curatedTitles) {
      await expect(recentSection.locator('.doc-card-title', { hasText: title.trim() })).toHaveCount(0)
    }

    // hero 的置顶文章同样不能再出现在「最近文章」里：dedupeRecent 的 featured 参数
    // 一旦漏传，首屏那篇就会在下方列表里重复一次。
    if (featureTitle) {
      await expect(recentSection.locator('.doc-card-title', { hasText: featureTitle.trim() })).toHaveCount(0)
    }

    // 「最近加入」社交模块已下线。
    await expect(page.locator('.people-list')).toHaveCount(0)
    await expect(page.locator('.aside-card', { hasText: '最近加入' })).toHaveCount(0)

    // CTA 收尾：关于 / RSS 常驻，联系入口取决于 owner.email 是否配置。
    const cta = page.locator('.home-cta-links')
    await expect(cta.locator('a[href="/feed.xml"]')).toHaveCount(1)
    await expect(cta.locator('a[href="/about"]')).toHaveCount(1)
  })
})
