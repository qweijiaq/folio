import { expect, test } from '@playwright/test'

// 性能面板守卫：SPA 切页后「本次路由」请求数必须重新统计（不是一直沿用首屏快照），
// 「会话累计」只增不减。LCP/CLS 是 load 级指标，跨路由不重置——UI 标注「本次加载」，
// 这里不去断言它们变化（那会是假数据）。

const REQUESTS = '#perf-hud-panel [data-metric="requests"]'

// 从「本次路由 N / 会话累计 M」两行里读出两个数（读不到给 -1，让断言失败而不是 NaN 冒烟）。
async function numbers(page) {
  const text = await page.locator(REQUESTS).innerText()
  return {
    route: Number(text.match(/本次路由\s*(\d+)/)?.[1] ?? -1),
    session: Number(text.match(/会话累计\s*(\d+)/)?.[1] ?? -1)
  }
}

// 瀑布条数：这一跳没有任何条目时 foot 不渲染，按 0 算。
async function waterfallCount(page) {
  const foot = page.locator('#perf-hud-panel .request-waterfall-foot')
  if ((await foot.count()) === 0) return 0
  return Number((await foot.innerText()).match(/共\s*(\d+)\s*条/)?.[1] ?? 0)
}

test('HUD re-counts requests after an SPA route change', async ({ page }) => {
  await page.goto('/articles')
  const trigger = page.locator('.perf-hud-trigger')
  const panel = page.locator('#perf-hud-panel')

  await trigger.click()
  await expect(panel).toBeVisible()
  // 一条拆两行：本次路由 / 会话累计，两行都要在（标签本身是文案契约的一部分）。
  await expect(page.locator(REQUESTS)).toContainText('本次路由')
  await expect(page.locator(REQUESTS)).toContainText('会话累计')
  // LCP 仍标「本次加载」：load 级指标，切页不重置，不要跟着路由翻篇。
  await expect(page.locator('#perf-hud-panel [data-metric="lcp"]')).toContainText('本次加载')
  const before = await numbers(page)
  expect(before.session).toBeGreaterThan(0)
  // 首屏没有「上一跳」：本次路由与会话累计必须是同一个数（初次路由解析不能算切页）。
  expect(before.route).toBe(before.session)

  // 关掉再走：验证的是「重开读到的是新路由的快照」，而不是面板一直开着。
  // 面板压在触发器上（都贴右下），所以关走 Esc（useModal 的栈顶关闭）而不是再点按钮。
  await page.keyboard.press('Escape')
  await expect(panel).toHaveCount(0)

  await page.locator('.doc-card').first().click()
  await page.waitForURL(/\/articles\/\d+$/)
  await expect(page.locator('h1').first()).toBeVisible()

  await trigger.click()
  await expect(panel).toBeVisible()
  // poll 等这一跳的资源条目落地（不 sleep 固定值）：本次路由 ≥ 1（详情 chunk + 接口），
  // 且严格小于会话累计——两个条件同时成立才说明真的按水位线切过，而不只是数字变了。
  await expect.poll(async () => {
    const now = await numbers(page)
    return now.route > 0 && now.route < now.session
  }).toBe(true)
  expect((await numbers(page)).session).toBeGreaterThan(before.session)
})

test('HUD 的瀑布只画本次路由的条目', async ({ page }) => {
  await page.goto('/articles')
  const trigger = page.locator('.perf-hud-trigger')

  await trigger.click()
  await page.getByRole('tab', { name: '请求' }).click()
  // 首屏那一次：水位线在 0，瀑布等于全部条目（与会话累计同量级），先记下来。
  await expect(page.locator('#perf-hud-panel .request-waterfall-foot')).toContainText('本次路由')
  const before = await waterfallCount(page)
  expect(before).toBeGreaterThan(1)

  await page.keyboard.press('Escape')
  await page.locator('.doc-card').first().click()
  await page.waitForURL(/\/articles\/\d+$/)
  await trigger.click()

  // 切页后瀑布收窄到这一跳新落地的条目：条数严格少于首屏那次，
  // 说明瀑布吃的是 routeResources 而不是会话累计。
  await expect
    .poll(() => waterfallCount(page), { message: '瀑布条目应收窄到本次路由' })
    .toBeLessThan(before)
})

test('页内锚点跳转不算切页，请求数不清零', async ({ page }) => {
  await page.goto('/articles/1')
  const trigger = page.locator('.perf-hud-trigger')

  await trigger.click()
  await page.waitForTimeout(800)
  const before = await numbers(page)
  expect(before.route).toBeGreaterThan(0)
  await page.keyboard.press('Escape')

  // 点一个目录锚点：fullPath 会多出 #xxx，但页面并没有换。
  const anchor = page.locator('main a[href^="#"]').first()
  await anchor.click()
  await expect.poll(() => page.url()).toContain('#')

  await trigger.click()
  // 水位线没被锚点推动，本次路由仍是非零的同一批条目。
  await expect.poll(async () => (await numbers(page)).route).toBe(before.route)
})
