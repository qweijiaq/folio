import { expect, test } from '@playwright/test'

// 动效基调的两条守卫：
// 1) 默认环境：模块进入视口后淡入完成（.is-revealed + 计算样式回到终态）；
// 2) prefers-reduced-motion: reduce：首屏之外、从未滚动到过的模块也必须是可见的，
//    证明 .reveal 的隐藏态不会把内容锁死（base.css 在 reduce 下直接写终态）。
//
// 隐藏态挂在 html.js-ready 下，所以这两条只验证「JS 已就绪」之后的行为；
// no-JS 可见性由 home-ssr.spec 覆盖（那条用例禁 JS 时首屏直出必须全可见）。

test.describe('首页模块入场', () => {
  test('滚动后模块点亮并落到终态', async ({ page }) => {
    await page.goto('/')
    // 入场只加在数据渲染出的分层 section 上（骨架期没有 reveal）。
    const cta = page.locator('.section.reveal').last()
    await expect(cta).toHaveCount(1)
    await expect(page.locator('html')).toHaveClass(/js-ready/)

    await cta.scrollIntoViewIfNeeded()
    await expect(cta).toHaveClass(/is-revealed/)

    // 终态不是只靠类名：位移必须归零、透明度回到 1，避免 transition 被打断后停在中间。
    await expect
      .poll(() =>
        cta.evaluate((el) => {
          const style = getComputedStyle(el)
          return `${style.opacity}|${style.transform}`
        })
      )
      .toBe('1|none')
  })
})

// 回归守卫：SPA 内从其他页导航回 / 时没有 boot 引导数据，首页先渲染骨架，
// 挂载瞬间 DOM 里一个 .reveal 都没有。观察器若因为「没有目标」而没建起来，
// 数据晚到后的 refresh 就扫不到任何东西，下方模块会永久停在 opacity:0、滚动也不恢复。
test.describe('SPA 回访首页', () => {
  test('站内导航回 / 后滚动到底，下方模块可见', async ({ page }) => {
    // /articles 不被 Go 注入 folio-boot（只有 / 注入），所以回到首页一定走
    // 「骨架 → fetch /site → refresh 补扫」这条非 boot 路径。
    await page.goto('/articles')
    await page.evaluate(() => {
      window.__spaMarker = 'kept'
    })

    await page.locator('.site-header .brand').click()
    await page.waitForURL((url) => new URL(url).pathname === '/')

    // 仍是同一个文档：确认这是 client-side 导航，没有经过二次 boot。
    expect(await page.evaluate(() => window.__spaMarker)).toBe('kept')

    const cta = page.locator('.section.reveal').last()
    const split = page.locator('.home-split.reveal')
    // 骨架期没有 .reveal，只有数据到齐后才出现这几个 section。
    await expect(cta).toHaveCount(1)
    await expect(page.locator('html')).toHaveClass(/js-ready/)

    await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight))
    await expect(cta).toHaveClass(/is-revealed/)
    await expect.poll(() => opacityOf(cta)).toBe('1')

    await split.scrollIntoViewIfNeeded()
    await expect(split).toHaveClass(/is-revealed/)
    await expect.poll(() => opacityOf(split)).toBe('1')
  })
})

function opacityOf(locator) {
  return locator.evaluate((el) => getComputedStyle(el).opacity)
}

test.describe('减少动效', () => {
  test.use({ reducedMotion: 'reduce' })

  test('未滚动到的模块也直接可见', async ({ page }) => {
    await page.goto('/')
    const cta = page.locator('.section.reveal').last()
    await expect(cta).toHaveCount(1)

    const state = await cta.evaluate((el) => {
      const style = getComputedStyle(el)
      return {
        opacity: style.opacity,
        transform: style.transform,
        duration: style.transitionDuration
      }
    })
    expect(state.opacity).toBe('1')
    expect(state.transform).toBe('none')
    // transition-duration 在 reduce 下被全局兜底压到毫秒级（1ms 或 0s）。
    expect(Number.parseFloat(state.duration)).toBeLessThanOrEqual(0.001)
  })
})
