import { expect, test } from '@playwright/test'

// 知识地图的触屏可用性：地图曾经只绑 mouse* 事件 + touch-action: none，
// 手指按住既拖不动地图，也无法把页面上下滚走——整块区域像被冻住。
// 这里在 390 视口用真实触摸事件锁两件事：
//   ① 竖划能滚页面（touch-action: pan-y 放行纵向手势）；
//   ② 横划能平移地图（Pointer Events 接管横向手势，外圈 g 的位移真的变了）。
// 双指捏合缩放是 P3，不在本用例范围；滚轮缩放见下面第二个用例。

async function touchSwipe(cdp, from, dx, dy, steps = 6) {
  await cdp.send('Input.dispatchTouchEvent', {
    type: 'touchStart',
    touchPoints: [{ x: from.x, y: from.y }]
  })
  for (let i = 1; i <= steps; i += 1) {
    await cdp.send('Input.dispatchTouchEvent', {
      type: 'touchMove',
      touchPoints: [{ x: from.x + (dx * i) / steps, y: from.y + (dy * i) / steps }]
    })
  }
  await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
}

// 取地图上靠上的一块作为手势起点：手机档地图往往一屏放不下，
// 用 scrollIntoView({block:'center'}) 把它摆到视口中间，起点再夹进视口内，
// 避免「手势落在已滚出屏幕的地图上」这类假失败。
// 站点开了 CSS 平滑滚动，scrollIntoView 之后 scrollY 还会继续走一小段，
// 必须等它停稳再返回，否则后面的「手势没让页面滚」断言会撞上这段余动。
async function grabPoint(map, page) {
  await map.evaluate((el) => el.scrollIntoView({ block: 'center', behavior: 'instant' }))
  await page.waitForFunction(
    () => {
      const now = window.scrollY
      if (window.__lastScrollY === now) return true
      window.__lastScrollY = now
      return false
    },
    null,
    { polling: 80, timeout: 4000 }
  )
  const box = await map.boundingBox()
  const viewport = page.viewportSize()
  const x = box.x + box.width / 2
  const y = Math.min(Math.max(box.y + box.height / 2, 40), viewport.height - 40)
  return { x, y }
}

const transformOf = (map) => map.evaluate((el) => el.querySelector('g').getAttribute('transform') || '')

test.describe('知识地图触屏', () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true })

  test('竖划滚页面、横划拖地图，两个方向都不再被吞', async ({ page }) => {
    await page.goto('/knowledge-map')
    const map = page.locator('svg.knowledge-map')
    await expect(map).toBeVisible()

    // 机制层面先确认一次：只有 pan-y 才允许纵向手势交给浏览器。
    const touchAction = await map.evaluate((el) => getComputedStyle(el).touchAction)
    expect(touchAction, 'touch-action 退回 none，手机上整块地图会吞掉页面滚动').toBe('pan-y')

    const cdp = await page.context().newCDPSession(page)

    // ① 竖划：页面必须滚起来。
    const from = await grabPoint(map, page)
    const scrollBefore = await page.evaluate(() => window.scrollY)
    await touchSwipe(cdp, from, 0, -160)
    await page.waitForTimeout(400)
    const scrollAfter = await page.evaluate(() => window.scrollY)
    expect(scrollAfter, '在地图上竖划没能滚动页面，touch-action 没放行纵向手势').toBeGreaterThan(scrollBefore + 40)

    // ② 横划：地图平移，外圈 g 的 translate 变了。
    const from2 = await grabPoint(map, page)
    const transformBefore = await transformOf(map)
    const scrollBeforeDrag = await page.evaluate(() => window.scrollY)
    await touchSwipe(cdp, from2, -70, 0)
    await page.waitForTimeout(300)
    const transformAfter = await transformOf(map)
    expect(transformAfter, '横划没有平移地图，Pointer Events 没接住触摸').not.toBe(transformBefore)
    const scrollAfterDrag = await page.evaluate(() => window.scrollY)
    expect(Math.abs(scrollAfterDrag - scrollBeforeDrag), '横划不该顺带把页面滚走').toBeLessThan(12)
  })
})

test.describe('知识地图滚轮', () => {
  test('滚轮缩放落在图内，且不带动页面滚动', async ({ page }) => {
    await page.goto('/knowledge-map')
    const map = page.locator('svg.knowledge-map')
    await expect(map).toBeVisible()

    const scaleOf = async () => {
      const match = (await transformOf(map)).match(/scale\(([\d.]+)\)/)
      return match ? Number(match[1]) : 1
    }

    const scaleBefore = await scaleOf()
    // 先滚到地图可见再记基线：scrollIntoViewIfNeeded 本身会改 scrollY，
    // 记在它之前会把「滚到地图」误判成「滚轮带滚动」。
    const point = await grabPoint(map, page)
    await page.waitForTimeout(150)
    const scrollBefore = await page.evaluate(() => window.scrollY)
    await page.mouse.move(point.x, point.y)
    await page.mouse.wheel(0, -120)
    await page.waitForTimeout(250)

    expect(await scaleOf(), '滚轮没有缩放地图').toBeGreaterThan(scaleBefore)
    // 图内滚轮被 preventDefault 吃掉，页面不该跟着跳。
    expect(Math.abs((await page.evaluate(() => window.scrollY)) - scrollBefore)).toBeLessThan(8)
  })
})
