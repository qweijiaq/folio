import { expect, test } from '@playwright/test'

// 性能面板守卫：SPA 切页后「本次路由」请求数必须重新统计（不是一直沿用首屏快照），
// 「会话累计」只增不减。LCP/CLS 是 load 级指标，跨路由不重置——UI 标注「本次加载」，
// 这里不去断言它们变化（那会是假数据）。
//
// 数字按 data-line 读（route / session 两行），不靠中文标签匹配：首屏还没切页时
// 第一行的标签是「本次加载」，按文案读会读空。

const PANEL = '#perf-hud-panel'
const ROUTE_NUM = `${PANEL} [data-line="route"] .perf-hud-line-num`
const SESSION_NUM = `${PANEL} [data-line="session"] .perf-hud-line-num`
const ROUTE_LABEL = `${PANEL} [data-line="route"] .perf-hud-line-label`

async function numbers(page) {
  const read = async (selector) => {
    const text = await page.locator(selector).innerText()
    const value = Number(text.trim())
    return Number.isFinite(value) ? value : -1
  }
  return { route: await read(ROUTE_NUM), session: await read(SESSION_NUM) }
}

// 瀑布条数：这一跳没有任何条目时 foot 不渲染，按 0 算。
async function waterfallCount(page) {
  const foot = page.locator(`${PANEL} .request-waterfall-foot`)
  if ((await foot.count()) === 0) return 0
  return Number((await foot.innerText()).match(/共\s*(\d+)\s*条/)?.[1] ?? 0)
}

test('HUD re-counts requests after an SPA route change', async ({ page }) => {
  await page.goto('/articles')
  const trigger = page.locator('.perf-hud-trigger')
  const panel = page.locator(PANEL)

  await trigger.click()
  await expect(panel).toBeVisible()
  // 首屏还没切页：第一行标「本次加载」，并且与会话累计同数。
  await expect(page.locator(ROUTE_LABEL)).toHaveText('本次加载')
  await expect(page.locator(SESSION_NUM)).toBeVisible()
  await expect(page.locator(`${PANEL} [data-line="session"] .perf-hud-line-label`)).toHaveText('会话累计')
  // LCP 仍标「本次加载」：load 级指标，切页不重置，不要跟着路由翻篇。
  await expect(page.locator(`${PANEL} [data-metric="lcp"]`)).toContainText('本次加载')
  // 等首屏条目计数稳定（一打开就采样到半截是常态）。
  await expect.poll(async () => (await numbers(page)).session).toBeGreaterThan(0)
  const before = await numbers(page)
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
  // 首跳也必须开表：切页后第一行改成「本次路由」——booted 闸门那种写法在这里
  // 会把首跳吞掉，水位线留在 0，于是本次路由 == 会话累计。
  await expect(page.locator(ROUTE_LABEL)).toHaveText('本次路由')
  // 本次路由 ≥ 1（详情 chunk + 接口），且严格小于会话累计——两个条件同时成立
  // 才说明真的按水位线切过，而不只是数字变了。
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
  await expect(page.locator(`${PANEL} .request-waterfall-foot`)).toContainText('本次加载')
  await expect
    .poll(() => waterfallCount(page), { message: '首屏瀑布应先画出条目' })
    .toBeGreaterThan(1)
  const before = await waterfallCount(page)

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
  // 不 sleep：等水位线之后的条目落地（首屏就是 0 水位线，条目陆续到达）。
  await expect.poll(async () => (await numbers(page)).route, { message: '首屏应有资源条目' }).toBeGreaterThan(0)
  const before = await numbers(page)
  await page.keyboard.press('Escape')

  // 点一个目录锚点：fullPath 会多出 #xxx，但页面并没有换。
  const anchor = page.locator('main a[href^="#"]').first()
  await anchor.click()
  await expect.poll(() => page.url()).toContain('#')

  await trigger.click()
  // 水位线没被锚点推动：本次路由仍是同一批条目。但按钮点完可能又落了新条目，
  // 所以断言「不少于切前」而不是严格相等（清零才是要防的回归）。
  await expect
    .poll(async () => {
      const now = await numbers(page)
      return now.route >= before.route && now.route > 0
    })
    .toBe(true)
})

test('同 path 切 query 不重置水位线', async ({ page }) => {
  await page.goto('/articles')
  const trigger = page.locator('.perf-hud-trigger')

  await trigger.click()
  await expect(page.locator(ROUTE_LABEL)).toHaveText('本次加载')
  await expect.poll(async () => (await numbers(page)).session, { message: '首屏应有资源条目' }).toBeGreaterThan(0)
  const before = await numbers(page)
  await page.keyboard.press('Escape')

  // 排序切换只改 query、path 不变（Search 逐键 push query 是同一类）。
  // 水位线不该被推动，本次路由不清零；标签也仍是「本次加载」，说明这一跳没开后表。
  await page.getByRole('button', { name: '最多阅读' }).click()
  await expect.poll(() => page.url()).toContain('sort=popular')
  await expect.poll(() => page.locator('.doc-card').first().isVisible()).toBe(true)

  await trigger.click()
  await expect(page.locator(ROUTE_LABEL)).toHaveText('本次加载')
  await expect
    .poll(async () => {
      const now = await numbers(page)
      return now.route >= before.route && now.route === now.session
    })
    .toBe(true)
})

test('本次路由的条目都在水位线之后', async ({ page }) => {
  await page.goto('/articles')
  const trigger = page.locator('.perf-hud-trigger')
  await trigger.click()
  await expect
    .poll(async () => Number(await page.locator(PANEL).getAttribute('data-route-count')))
    .toBeGreaterThan(0)
  await expect(page.locator(PANEL)).toHaveAttribute('data-route-baseline', '1')
  await page.keyboard.press('Escape')

  await page.locator('.doc-card').first().click()
  await page.waitForURL(/\/articles\/\d+$/)
  await trigger.click()

  // 真断言：切页后基线解除，本次路由里每条 startTime 都 ≥ 水位线
  // （HUD 把水位线与最早一条 startTime 挂成 data 属性，直接比数字，不猜文案）。
  await expect(page.locator(PANEL)).toHaveAttribute('data-route-baseline', '0')
  await expect
    .poll(
      async () => {
        const panel = page.locator(PANEL)
        const min = Number(await panel.getAttribute('data-route-min-start'))
        const watermark = Number(await panel.getAttribute('data-route-watermark'))
        return watermark > 0 && min >= watermark
      },
      { message: '本次路由的条目都必须晚于水位线' }
    )
    .toBe(true)
  const route = Number(await page.locator(PANEL).getAttribute('data-route-count'))
  expect(route).toBeGreaterThan(0)
  const now = await numbers(page)
  expect(now.route).toBe(route)
  // 水位线是切页那一刻，因此本次路由必然只是会话的一个真子集。
  expect(now.route).toBeLessThan(now.session)
  // 瀑布画的就是这一批条目，条数必须与本次路由计数一致。
  await page.getByRole('tab', { name: '请求' }).click()
  expect(await waterfallCount(page)).toBe(route)
})
