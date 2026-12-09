import { expect, test } from '@playwright/test'
import { apiLogin, authHeader, loginHeadersWithIP } from './helpers'

// 字号阶梯守卫：同一页面的标题必须严格单调（h1 > h2 > h3），且相邻至少差 8%。
// 只看计算后的 px——令牌（clamp / rem）算错、某个卡片名写了裸 rem、或断点里
// 单独放大某级标题，都会在这里被抓住。
//
// 阶梯里的 h 级取「视觉上真的在当层级用」的元素：
// - 项目页：页标题 / 行标题
// - 关于页：页标题 / 三块并排与精选代表作（同层两个选择器）/ 小节标题
// - 时间线：页标题 / 年份 / 条目标题。月份标签是 12px 的日期注脚，已从 <h3> 改成
//   <p>（否则大纲里出现"12px 的 h3 在 19.2px 的 h3 之上"的字号倒挂），不再参与阶梯。

const ip = loginHeadersWithIP('10.9.5.7')

const viewports = [
  { width: 375, height: 812 },
  { width: 768, height: 900 },
  { width: 1024, height: 900 },
  { width: 1440, height: 900 }
]

const MIN_RATIO = 1.08

async function maxFontSize(page, selector) {
  const px = await page.evaluate((sel) => {
    const els = Array.from(document.querySelectorAll(sel))
    if (!els.length) return null
    return Math.max(...els.map((el) => parseFloat(getComputedStyle(el).fontSize)))
  }, selector)
  expect(px, `${selector} 没有渲染出任何元素`).not.toBeNull()
  return px
}

async function assertLadder(page, selectors, label) {
  const sizes = []
  for (const selector of selectors) {
    sizes.push({ selector, px: await maxFontSize(page, selector) })
  }
  for (let i = 1; i < sizes.length; i++) {
    const prev = sizes[i - 1]
    const cur = sizes[i]
    const ratio = prev.px / cur.px
    expect(
      ratio,
      `${label}：${prev.selector} ${prev.px}px 与 ${cur.selector} ${cur.px}px 的比值 ${ratio.toFixed(3)} 不足 ${MIN_RATIO}`
    ).toBeGreaterThanOrEqual(MIN_RATIO)
  }
  return sizes
}

test.describe('页面内字号阶梯', () => {
  test('项目页：页标题 > 行标题', async ({ page }) => {
    for (const vp of viewports) {
      await page.setViewportSize(vp)
      await page.goto('/projects')
      await expect(page.locator('.page-hero h1')).toBeVisible()
      await assertLadder(
        page,
        ['.page-hero h1', '.project-row h3'],
        `项目页 ${vp.width}px`
      )
    }
  })

  test('时间线：年份 > 条目标题', async ({ page }) => {
    for (const vp of viewports) {
      await page.setViewportSize(vp)
      await page.goto('/timeline')
      await expect(page.locator('.timeline-year h2').first()).toBeVisible()
      await expect(page.locator('.timeline-body h3').first()).toBeVisible()
      await assertLadder(
        page,
        ['.page-hero h1', '.timeline-year h2', '.timeline-body h3'],
        `时间线 ${vp.width}px`
      )
    }
  })
})
