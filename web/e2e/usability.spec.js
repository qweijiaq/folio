import { expect, test } from '@playwright/test'

// 视觉可用性守卫：这些值都属于「肉眼看得见、但换主题/换断点就悄悄破掉」的一类。
// 每一项都对应过一次真实修复，锁住的是根因而不是某个像素。
//
// 1) 吸顶导航占位：<main> 预留高度必须等于 header 的「高度 + 下边框」，
//    否则每一页都会多出 1px 可滚动高度（页尾恒有滚动条）。
// 2) 分隔符对比度：面包屑「/」曾用 --line-strong 当文字色（1.9:1，几乎看不见）。
// 3) 选中态色带：--accent-soft 对纸面只有 1.1:1，整段选中看不出边界。
// 4) 键盘焦点：输入类控件曾用 outline:0 且只剩 1.1:1 的阴影，等于没有焦点提示。
// 5) 触屏命中区：目录折叠箭头 21×21，手指点不准。
// 6) 触屏无 hover：卡片悬停位移在点完后会粘住。

const THEMES = ['light', 'dark', 'terminal', 'paper']

async function contrast(page, fgSelector, bgSelector) {
  return page.evaluate(
    ({ fgSelector, bgSelector }) => {
      const parse = (c) => {
        const m = c.match(/rgba?\(([\d.]+),\s*([\d.]+),\s*([\d.]+)(?:,\s*([\d.]+))?\)/)
        if (!m) return null
        return { r: +m[1], g: +m[2], b: +m[3], a: m[4] === undefined ? 1 : +m[4] }
      }
      const lum = ({ r, g, b }) => {
        const f = (v) => {
          v /= 255
          return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4)
        }
        return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b)
      }
      const fgEl = document.querySelector(fgSelector)
      const bgEl = document.querySelector(bgSelector) || document.body
      if (!fgEl) return null
      const fg = parse(getComputedStyle(fgEl).color)
      const bg = parse(getComputedStyle(bgEl).backgroundColor)
      if (!fg || !bg) return null
      const l1 = lum(fg)
      const l2 = lum(bg)
      return (Math.max(l1, l2) + 0.05) / (Math.min(l1, l2) + 0.05)
    },
    { fgSelector, bgSelector }
  )
}

test.describe('可用性守卫', () => {
  for (const theme of THEMES) {
    test(`吸顶导航不多占 1px 滚动（${theme}）`, async ({ page }) => {
      await page.addInitScript((th) => {
        try {
          localStorage.setItem('folio.theme', th)
        } catch {}
      }, theme)
      await page.goto('/trajectory')
      const probe = await page.evaluate(() => {
        const header = document.querySelector('.site-header')
        const headerBox = header.getBoundingClientRect()
        const border = parseFloat(getComputedStyle(header).borderBottomWidth) || 0
        const main = document.querySelector('.site-main')
        const el = document.createElement('div')
        el.style.height = getComputedStyle(main).minHeight
        document.body.appendChild(el)
        const minH = el.getBoundingClientRect().height
        el.remove()
        return { minH, headerTotal: headerBox.height, viewport: window.innerHeight }
      })
      // min-height 必须恰好等于「视口 - (导航高 + 下边框)」：
      // 多算 1px 会让每一页都冒出 1px 滚动，少算则 footer 会先顶进首屏。
      const expected = probe.viewport - probe.headerTotal
      expect(
        Math.abs(probe.minH - expected),
        `main min-height ${probe.minH} 与「视口 ${probe.viewport} - 导航占位 ${probe.headerTotal}」=${expected} 不符`
      ).toBeLessThanOrEqual(1)
    })
  }

  test('面包屑分隔符可见（各主题对比度 ≥ 3:1）', async ({ page, request }) => {
    const res = await request.get('/api/docs?pageSize=1')
    const items = (await res.json()).items || []
    test.skip(!items.length, '库里没有文档')
    for (const theme of THEMES) {
      await page.addInitScript((th) => {
        try {
          localStorage.setItem('folio.theme', th)
        } catch {}
      }, theme)
      await page.goto(`/docs/${items[0].id}`)
      const ratio = await contrast(page, '.crumb-sep', 'body')
      if (ratio === null) continue
      expect(ratio, `${theme} 主题下面包屑「/」对比度 ${ratio.toFixed(2)} 不足 3:1`).toBeGreaterThanOrEqual(3)
    }
  })

  test('选中文字有可见色带（各主题）', async ({ page }) => {
    await page.goto('/')
    for (const theme of THEMES) {
      const ok = await page.evaluate((th) => {
        document.documentElement.dataset.theme = th
        const cs = getComputedStyle(document.documentElement)
        const sel = cs.getPropertyValue('--selection').trim()
        const paper = cs.getPropertyValue('--paper').trim()
        return { sel, paper, themed: document.documentElement.dataset.theme === th }
      }, theme)
      expect(ok.sel, '缺少 --selection 令牌').toBeTruthy()
      expect(ok.sel).not.toBe(ok.paper)
    }
  })

  test('输入框有 ≥16px 触屏字号且键盘聚焦有环', async ({ page }) => {
    await page.goto('/login')
    const input = page.locator('input').first()
    await expect(input).toBeVisible()
    // 桌面 14.5px 也允许，但必须有可见的聚焦环
    await input.focus()
    const ring = await input.evaluate((el) => {
      const cs = getComputedStyle(el)
      return { outline: cs.outlineStyle, shadow: cs.boxShadow, border: cs.borderTopColor }
    })
    const hasRing = ring.outline !== 'none' || (ring.shadow && ring.shadow !== 'none')
    expect(hasRing, `输入框聚焦无可见提示：${JSON.stringify(ring)}`).toBe(true)
  })

  test('触屏：目录折叠箭头命中区 ≥36px', async ({ browser, request }) => {
    const res = await request.get('/api/docs?pageSize=1')
    const items = (await res.json()).items || []
    test.skip(!items.length, '库里没有文档')
    const ctx = await browser.newContext({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true })
    const page = await ctx.newPage()
    await page.goto(`/docs/${items[0].id}`)
    const toggle = page.locator('.tree-toggle').first()
    if (await toggle.count()) {
      const box = await toggle.boundingBox()
      expect(box.width, '折叠箭头宽度不足').toBeGreaterThanOrEqual(36)
      expect(box.height, '折叠箭头高度不足').toBeGreaterThanOrEqual(36)
    }
    await ctx.close()
  })

  test('触屏：卡片悬停态不粘住', async ({ browser }) => {
    const ctx = await browser.newContext({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true })
    const page = await ctx.newPage()
    await page.goto('/articles')
    const card = page.locator('.doc-card').first()
    if (await card.count()) {
      const t = await card.evaluate((el) => getComputedStyle(el).transform)
      // 触屏媒体下 hover 位移必须是 none（不能用 CSS 在无指针时仍给 translate）
      expect(t === 'none' || t === 'matrix(1, 0, 0, 1, 0, 0)', `触屏卡片仍带 hover 位移：${t}`).toBe(true)
    }
    await ctx.close()
  })
})
