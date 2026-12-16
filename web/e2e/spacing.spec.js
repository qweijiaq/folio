import { expect, test } from '@playwright/test'
import { apiLogin, login, loginHeadersWithIP } from './helpers'

// 间距与封面残留守卫（2026-12-09 复盘）：
// ① 文章页头部各块必须保持呼吸间距——负 margin 曾把「收录于合集」顶到 byline 上；
// ② 站内封面已整体下线（分享卡/编辑器/列表卡），cover-img 不得回流。

test.describe('间距与封面残留守卫', () => {
  test('文章页头部链保持 ≥12px 间距', async ({ page }) => {
    await page.goto('/articles/1')
    await page.waitForSelector('.prose-sheet')
    const gaps = await page.evaluate(() => {
      const y = (sel) => {
        const el = document.querySelector(sel)
        if (!el) return null
        const r = el.getBoundingClientRect()
        return { top: r.top + scrollY, bottom: r.bottom + scrollY }
      }
      const chain = ['.article-kicker', '.article-head h1', '.article-abstract', '.article-byline', '.article-series-note', '.prose-sheet']
        .map(y)
      const out = []
      for (let i = 1; i < chain.length; i++) {
        // 合集行可能未配置（无 series）：跳过缺失环节。
        if (chain[i] && chain[i - 1]) out.push(chain[i].top - chain[i - 1].bottom)
      }
      return out
    })
    expect(gaps.length).toBeGreaterThanOrEqual(3)
    for (const gap of gaps) {
      expect(gap, `头部块间距 ${gap}px 不足 12px`).toBeGreaterThanOrEqual(12)
    }
  })

  test('翻页与返回行、评论区分层', async ({ page }) => {
    await page.goto('/articles/1')
    await page.waitForSelector('.article-back-row')
    const gap = await page.evaluate(() => {
      const pager = document.querySelector('.docs-pager')
      const row = document.querySelector('.article-back-row')
      return row.getBoundingClientRect().top - pager.getBoundingClientRect().bottom
    })
    expect(gap, `翻页→返回行间距 ${gap}px 过挤`).toBeGreaterThanOrEqual(20)
  })

  test('站内不再渲染封面画布', async ({ page, request }) => {
    await page.context().grantPermissions(['clipboard-read', 'clipboard-write'])
    await page.goto('/articles/1?from=search')
    await page.locator('.sheet-actions').getByRole('button', {name:'更多'}).click()
    await page.locator('.sheet-actions button').filter({ hasText: '复制链接' }).click()
    await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toBe(new URL('/articles/1', page.url()).href)
    await expect(page.locator('.share-card')).toHaveCount(0)
    // 列表页与详情页
    for (const path of ['/articles', '/docs', '/articles/1']) {
      await page.goto(path)
      await page.waitForSelector('.page')
      await expect(page.locator('.cover-img'), `${path} 不应再出现封面画布`).toHaveCount(0)
    }
    await page.goto('/articles')
    await expect(page.locator('.filter-bar')).toBeVisible()
    await expect(page.getByText('最多点赞')).toHaveCount(0)
    await expect(page.locator('.random-wander')).toHaveCount(0)
  })

  test('编辑器不再带自动封面面板', async ({ page, request }) => {
    await apiLogin(request, 'weijia', loginHeadersWithIP('10.42.7.1'))
    await page.setExtraHTTPHeaders(loginHeadersWithIP('10.42.7.2'))
    await login(page, 'weijia')
    await page.goto('/write')
    await page.waitForSelector('#editor-title')
    await expect(page.locator('.editor-cover')).toHaveCount(0)
    await expect(page.locator('.cover-img')).toHaveCount(0)
  })
})
