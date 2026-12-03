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
    const cta = page.locator('.home-cta.reveal')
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

test.describe('减少动效', () => {
  test.use({ reducedMotion: 'reduce' })

  test('未滚动到的模块也直接可见', async ({ page }) => {
    await page.goto('/')
    const cta = page.locator('.home-cta.reveal')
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
