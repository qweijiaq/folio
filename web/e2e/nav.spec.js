import { expect, test } from '@playwright/test'
import { apiLogin, authHeader, loginHeadersWithIP } from './helpers'

// 本 spec 需要登录态（staff 才有页尾「我的」入口）。
// 浏览器登录会走 /auth/login 的 IP 限流桶（20 次 / 5 分钟，全量套件共用，
// 且成功登录只重置「按用户」那个桶），这里改用接口登录 + 注入会话 Cookie：
// 既省配额，也不依赖登录页的表单时序。
async function loginAs(page, request, username, ip) {
  const token = await apiLogin(request, username, loginHeadersWithIP(ip))
  await page.context().addCookies([{ name: 'folio_token', value: token, url: test.info().project.use.baseURL }])
}

test('移动菜单限高自滚，390×260 下能滚到底部点到「我的」', async ({ page, request }) => {
  await page.setViewportSize({ width: 390, height: 260 })
  await loginAs(page, request, 'weijia', '10.9.7.11')
  await page.goto('/articles')
  await page.locator('.mobile-toggle').click()

  const nav = page.locator('.mobile-nav')
  await expect(nav).toBeVisible()

  // ① 菜单不再溢出视口：自身高度 ≤ 视口 − header（68px），且可滚。
  const box = await nav.boundingBox()
  expect(box.height).toBeLessThanOrEqual(260 - 68 + 1)
  const scrollable = await nav.evaluate((el) => el.scrollHeight > el.clientHeight)
  expect(scrollable).toBe(true)

  // ② body 被锁住：菜单开着时页面不跟着滚（否则 header 会被顶出屏幕）。
  expect(await page.evaluate(() => document.body.style.overflow)).toBe('hidden')

  // ③ 滚到菜单底部后页尾入口就在视口内并可以点。
  await nav.evaluate((el) => el.scrollTo({ top: el.scrollHeight }))
  const mine = nav.getByRole('link', { name: '我的', exact: true })
  await expect(mine).toBeInViewport()

  // ④ 关闭按钮始终可达（header 吸在顶部，没有被滚走）。
  const toggle = page.locator('.mobile-toggle')
  await expect(toggle).toBeInViewport()
  await toggle.click()
  await expect(nav).toHaveCount(0)
  // 关掉菜单要把 body 锁还回去，否则整站不能再滚动。
  expect(await page.evaluate(() => document.body.style.overflow)).toBe('')
})

test('admin 角色下拉开合时没有横向跳变', async ({ page, request }) => {
  await loginAs(page, request, 'weijia', '10.9.7.31')
  await page.goto('/admin?tab=users')
  const trigger = page.locator('#new-user-role')
  await expect(trigger).toBeHidden()
  await page.locator('.user-create summary').press('Enter')
  await expect(trigger).toBeVisible()
  // 先手动滚进视口并等停：SelectBox 把「页面滚动」当成菜单该关的信号
  // （onWindowScroll），若等到 click() 自己触发滚动对齐，菜单会开完立刻被关。
  await trigger.scrollIntoViewIfNeeded()
  await page.waitForTimeout(400)

  // 拉长过渡，否则 160ms 内在 CI 上取样可能只拿到终态帧。
  await page.addStyleTag({ content: '.dropdown-enter-active,.dropdown-leave-active{transition-duration:1s !important}' })

  await trigger.click()
  const menu = page.locator('.select-box-menu')
  await expect(menu).toHaveCount(1)
  // 菜单的 left/top 由 positionMenu 在 nextTick 里写成行内样式，等它落地再取样。
  await expect
    .poll(() => menu.evaluate((el) => el.style.left), { timeout: 4_000 })
    .not.toBe('')

  const result = await menu.evaluate(async (el) => {
    const expected = parseFloat(el.style.left)
    const xs = []
    const frame = () => new Promise((resolve) => requestAnimationFrame(resolve))
    const sample = async (ms) => {
      const start = performance.now()
      while (performance.now() - start < ms && el.isConnected) {
        xs.push(el.getBoundingClientRect().left)
        await frame()
      }
    }
    await sample(250)
    // 采样过半时在文档上派发 mousedown（点菜单外面）收起，把 leave 帧也覆盖进来。
    // 不用 locator.click()/press()：那会先滚动对齐，onWindowScroll 抢先把菜单关掉，
    // 事件时序就不再是单纯的「开 → 关」。
    el.ownerDocument.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
    await sample(350)
    return { expected, xs }
  })

  expect(result.xs.length).toBeGreaterThan(6)
  const maxDrift = Math.max(...result.xs.map((x) => Math.abs(x - result.expected)))
  expect(maxDrift, `过渡帧横向偏离 ${maxDrift}px（样本 ${result.xs.join(', ')}）`).toBeLessThanOrEqual(1)

  await expect(menu).toHaveCount(0)
})

test('文章详情底部有「返回文章列表」，位置在评论之前', async ({ page, request }) => {
  const res = await request.get('/api/docs?kind=article&pageSize=1')
  const items = (await res.json()).items || []
  expect(items.length, '库里需要至少一篇文章').toBeGreaterThan(0)

  await page.goto(`/articles/${items[0].id}`)
  const back = page.locator('.article-body .article-back')
  await expect(back).toHaveAttribute('href', '/articles')
  await expect(back).toContainText('返回文章列表')

  // 结构位置：文案里的「评论之前」要靠 DOM 顺序保证，光看可见不算。
  const order = await page.evaluate(() => {
    const back = document.querySelector('.article-body .article-back')
    const comment = document.querySelector('.article-body .comment-section')
    if (!back || !comment) return null
    return Boolean(back.compareDocumentPosition(comment) & Node.DOCUMENT_POSITION_FOLLOWING)
  })
  expect(order, '返回链接应在评论区之前').toBe(true)

  // 点它必须落到列表页（不是首页，也不留在原地）。
  await back.click()
  await page.waitForURL('**/articles')
})

test('footer 只留一行落款与 RSS', async ({ page }) => {
  await page.goto('/')
  const footer = page.locator('.site-footer')
  // 页脚收成落款：只有 RSS 一条链接（备案是 span 里的可选外链）。
  expect(await footer.locator('.footer-quiet-links a').count()).toBe(1)
  await expect(footer.getByRole('link', { name: 'RSS' })).toBeVisible()

  // 导航链接不再在页脚重复倾倒。
  for (const name of ['全部文章', '知识库', '书单影音', '知识图谱', '资源库', '关于本站']) {
    await expect(footer.getByRole('link', { name })).toHaveCount(0)
  }
})

test('桌面主导航保留文章和知识库，头像菜单支持键盘返回', async ({ page, request }) => {
  await loginAs(page, request, 'weijia', '10.9.7.32')
  await page.goto('/series')
  await expect(page.locator('.primary-nav a')).toHaveText(['文章', '知识库'])
  await expect(page.locator('.primary-nav .is-active')).toHaveText('文章')
  const avatar = page.getByRole('button', { name: '用户菜单' })
  await avatar.press('Enter')
  for (const path of ['write', 'me', 'admin']) {
    await expect(page.locator(`.user-dropdown a[href="/${path}"]`)).toBeVisible()
  }
  await page.keyboard.press('Tab')
  await page.keyboard.press('Escape')
  await expect(avatar).toBeFocused()
  await expect(page.locator('.user-dropdown')).toHaveCount(0)
})

test('旧书签跳转到保留栏目', async ({ page }) => {
  for (const [oldPath, target] of [['collections/17','series'], ['reading','articles'], ['reports','articles'], ['media/video',''], ['watch',''], ['links',''], ['changelog',''], ['trajectory',''], ['questions',''], ['shouts','']]) {
    await page.goto('/' + oldPath + '?page=9')
    await expect(page).toHaveURL('/' + target)
  }
})
