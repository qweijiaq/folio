import { expect, test } from '@playwright/test'
import { apiLogin, authHeader, loginHeadersWithIP } from './helpers'

// 字号阶梯守卫：同一页面的标题必须严格单调（h1 > h2 > h3），且相邻至少差 8%。
// 只看计算后的 px——令牌（clamp / rem）算错、某个卡片名写了裸 rem、或断点里
// 单独放大某级标题，都会在这里被抓住。项目墙的卡片标题曾用裸 1.45rem 反超分组 h2。
//
// 阶梯里的 h 级取「视觉上真的在当层级用」的元素：
// - 项目墙：页标题 / 分组标题 / 卡片标题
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
  test('项目墙：分组标题 > 卡片标题', async ({ page, request }) => {
    const token = await apiLogin(request, 'weijia', ip)
    const stamp = Date.now()
    const ids = []
    try {
      for (const [title, featured] of [[`代表作 ${stamp}`, true], [`在做 ${stamp}`, false]]) {
        const res = await request.post('/api/admin/projects', {
          headers: authHeader(token),
          data: {
            title,
            outcome: '一句成果。',
            url: 'https://example.org/ladder',
            featured,
            status: 'active',
            visible: true,
            sort: featured ? 2 : 1
          }
        })
        expect(res.status()).toBe(201)
        ids.push((await res.json()).project.id)
      }

      for (const vp of viewports) {
        await page.setViewportSize(vp)
        await page.goto('/projects')
        await expect(page.locator('.project-head h3').first()).toBeVisible()
        await assertLadder(
          page,
          ['.page-hero h1', '.project-section-head h2', '.project-head h3'],
          `项目墙 ${vp.width}px`
        )
      }
    } finally {
      for (const id of ids) {
        await request.delete(`/api/admin/projects/${id}`, { headers: authHeader(token) })
      }
    }
  })

  test('关于页：三块小标题与精选代表作同级', async ({ page }) => {
    for (const vp of viewports) {
      await page.setViewportSize(vp)
      await page.goto('/about')
      await expect(page.locator('.about-org h2').first()).toBeVisible()

      const sizes = await assertLadder(
        page,
        ['.about-person h1', '.about-org h2', '.about-subhead'],
        `关于页 ${vp.width}px`
      )

      // 两类 h2 是同层，必须同值（曾出现 22.4 与 20.8 只差 1.6px 的近同层）。
      const sectionHead = await maxFontSize(page, '.about-section-head h2')
      expect(sectionHead, `关于页 ${vp.width}px 两处 h2 字号不一致：${sizes[1].px} / ${sectionHead}`).toBe(sizes[1].px)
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
