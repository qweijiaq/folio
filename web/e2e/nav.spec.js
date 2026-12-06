import { expect, test } from '@playwright/test'
import { apiLogin, authHeader, loginHeadersWithIP } from './helpers'

// 入口收编守卫：全站 20 来个资源入口不再堆在 footer，统一走头部「资源」下拉
// （桌面 hover/点击）与移动菜单分组。这里断言的是「入口在哪、能不能开合」，
// 具体清单归属由 web/src/data/siteMenu.test.js 保证。

// 本 spec 需要登录态（staff 才有页尾「我的」与 about 的后台入口）。
// 浏览器登录会走 /auth/login 的 IP 限流桶（20 次 / 5 分钟，全量套件共用，
// 且成功登录只重置「按用户」那个桶），这里改用接口登录 + 注入会话 Cookie：
// 既省配额，也不依赖登录页的表单时序。
async function loginAs(page, request, username, ip) {
  const token = await apiLogin(request, username, loginHeadersWithIP(ip))
  await page.context().addCookies([{ name: 'folio_token', value: token, url: 'http://127.0.0.1:8091' }])
}

test('desktop 资源 panel opens by click, lists 书单影音 and closes on Esc', async ({ page }) => {
  await page.goto('/articles')
  const trigger = page.locator('.nav-resource')
  await expect(trigger).toBeVisible()
  await expect(trigger).toHaveAttribute('aria-haspopup', 'dialog')
  await expect(trigger).toHaveAttribute('aria-controls', 'resource-panel')
  await expect(trigger).toHaveAttribute('aria-expanded', 'false')

  await trigger.click()
  await expect(trigger).toHaveAttribute('aria-expanded', 'true')
  const panel = page.locator('.resource-panel')
  await expect(panel).toBeVisible()
  await expect(panel.getByRole('link', { name: '书单影音' })).toBeVisible()

  await page.keyboard.press('Escape')
  await expect(panel).toHaveCount(0)
  await expect(trigger).toHaveAttribute('aria-expanded', 'false')
})

test('desktop 资源 panel opens on hover and closes after the pointer leaves', async ({ page }) => {
  await page.goto('/articles')
  await page.locator('.nav-resource').hover()
  const panel = page.locator('.resource-panel')
  await expect(panel).toBeVisible()

  // 移出触发区（停到品牌上）：200ms 延时关，poll 等到面板消失。
  // 用 header 内的 brand：footer 也有一个 .brand，裸选择器会撞 strict mode。
  await page.locator('.site-header .brand').hover()
  await expect(panel).toHaveCount(0)
})

test('picking an entry in the 资源 panel navigates and closes the panel', async ({ page }) => {
  await page.goto('/articles')
  await page.locator('.nav-resource').click()
  await page.locator('.resource-panel').getByRole('link', { name: '书单影音' }).click()
  await page.waitForURL('**/reading')
  await expect(page.locator('.resource-panel')).toHaveCount(0)
})

test('mobile menu groups the resources and hides staff-only entries', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 800 })
  await page.goto('/articles')

  // 桌面的下拉按钮在窄屏收起（走移动菜单）。
  await expect(page.locator('.nav-resource')).toBeHidden()

  await page.locator('.mobile-toggle').click()
  const nav = page.locator('.mobile-nav')
  await expect(nav).toBeVisible()
  await expect(nav.getByRole('heading', { name: '读', exact: true })).toBeVisible()
  await expect(nav.getByRole('link', { name: '知识地图' })).toBeVisible()
  // 未登录时「参与」组整组为空：staff 项与需登录项都不渲染。
  await expect(nav.getByRole('link', { name: '写文章' })).toHaveCount(0)
  await expect(nav.getByRole('heading', { name: '参与', exact: true })).toHaveCount(0)
})

// 390×800 实测量到匿名态菜单高 1062px、staff 态 1304px，都远超一屏：
// 修复前「工具」组（544px 起）与「参与」组（1096px 起）整组在视口外，
// 且 body 跟着滚会把 header 顶走，关闭按钮 top 变成 -315px。
// 现在菜单限高到视口减吸顶栏并在自己内部滚动，页尾的「我的」必须滚得到、点得着。
test('移动菜单限高自滚，390×800 下能滚到底部点到「我的」', async ({ page, request }) => {
  await page.setViewportSize({ width: 390, height: 800 })
  await loginAs(page, request, 'weijia', '10.9.7.11')
  await page.goto('/articles')
  await page.locator('.mobile-toggle').click()

  const nav = page.locator('.mobile-nav')
  await expect(nav).toBeVisible()

  // ① 菜单不再溢出视口：自身高度 ≤ 视口 − header（68px），且可滚。
  const box = await nav.boundingBox()
  expect(box.height).toBeLessThanOrEqual(800 - 68 + 1)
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

// hover 横扫两个导航项时面板不该闪开闪关：开盘 120ms 延时把「路过」过滤掉。
// 注意这里用同步 count() 而不是 expect(...).toHaveCount(0)：后者会一直轮询到
// 8s 超时，关闭延时（200ms）总会让它变绿，等于什么都没断言。
test('快速扫过导航项不会闪开资源面板，停留后正常打开', async ({ page }) => {
  await page.goto('/articles')
  const panel = page.locator('.resource-panel')
  const navResource = page.locator('.nav-resource')

  // 扫过去：hover 触发面后立刻移开，停留时间远小于 120ms 开盘阈值。
  await page.locator('.primary-nav .nav-link').first().hover()
  await navResource.hover()
  await page.mouse.move(5, 400)
  // 80ms 处取一次快照：此时关盘延时（200ms）还没到，
  // 若没有开盘去抖，面板已经可见了。
  await page.waitForTimeout(80)
  expect(await panel.count()).toBe(0)
  // 再等过两个定时器，确认全程没出现过。
  await page.waitForTimeout(300)
  expect(await panel.count()).toBe(0)

  // 真停留：120ms 之后面板出现（等 250ms 留出余量）。
  await navResource.hover()
  await page.waitForTimeout(250)
  await expect(panel).toBeVisible()
})

// 面板靠 left:50% + translateX(-50%) 居中；过渡帧里丢掉 X 分量会让面板
// 右移半个自身宽度，页面横向冲出（901px 视口实测多出 1137px）。
test('901×800 打开资源面板不产生横向溢出', async ({ page }) => {
  await page.setViewportSize({ width: 901, height: 800 })
  await page.goto('/articles')
  await page.locator('.nav-resource').click()
  await expect(page.locator('.resource-panel')).toBeVisible()

  // 动画结束态与过渡中都不该溢出：连看三帧，任何一帧冲出都算回归。
  for (let i = 0; i < 3; i += 1) {
    const [scrollWidth, clientWidth] = await page.evaluate(() => [
      document.documentElement.scrollWidth,
      document.documentElement.clientWidth
    ])
    expect(scrollWidth).toBeLessThanOrEqual(clientWidth)
    await page.waitForTimeout(60)
  }
})

// 选择器（SelectBox）复用 .dropdown 过渡，但它的菜单是 Teleport 到 body 的
// position: fixed 元素，X 分量恒为 0。过渡里若照抄资源面板的 translateX(-50%)，
// 每次开合都会横向滑半个菜单宽度（≈80px）。这里把过渡拉长到 1s，开合两段逐帧
// 取 getBoundingClientRect().left，与 JS 写进 style 的 left 对齐——任何一帧横向偏移都算回归。
test('admin 角色下拉开合时没有横向跳变', async ({ page, request }) => {
  await loginAs(page, request, 'weijia', '10.9.7.31')
  await page.goto('/admin?tab=users')
  const trigger = page.locator('#new-user-role')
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

// 访客进 /about 折叠区不该看到 staff 专属的「代码考古 / 构建地图」——
// 点了会被路由守卫弹回，等于一路死链。staff 登录后仍然要能看到。
test('关于页折叠区的后台入口只对 staff 渲染', async ({ page, request }) => {
  await page.goto('/about')
  await page.locator('.about-stack-details summary').click()
  await expect(page.locator('.about-stack-deeper')).toHaveCount(0)

  await loginAs(page, request, 'weijia', '10.9.7.12')
  await page.goto('/about')
  await page.locator('.about-stack-details summary').click()
  await expect(page.locator('.about-stack-deeper')).toBeVisible()
  await expect(page.locator('.about-stack-deeper').getByRole('link', { name: '代码考古' })).toBeVisible()
})

// 资源页的导航归属：头部「资源」是下拉按钮而不是跳转链接，挂不上 RouterLink 的
// active-class，以前站在 /media、/faq 这些页上时主导航一片灰，读者看不出自己在哪一区。
// 这里断言按钮本体带上与主五链同款的 .nav-link.is-active，且同屏只该亮这一项。
test('资源页点亮头部「资源」按钮', async ({ page }) => {
  const trigger = page.locator('.nav-resource')

  for (const path of ['/media', '/faq', '/links']) {
    await page.goto(path)
    await expect(trigger, `${path} 上「资源」没有高亮`).toHaveClass(/is-active/)
    // 主五链同时不该亮：高亮是「当前区」的信号，两项同时亮就失去意义。
    await expect(page.locator('.primary-nav .nav-link.is-active')).toHaveCount(1)
  }

  // 回到主导航自己的页面：资源按钮要灭掉，这一项让给「文章」。
  await page.goto('/articles')
  await expect(trigger).not.toHaveClass(/is-active/)
  await expect(page.locator('.primary-nav .nav-link.is-active')).toHaveText('文章')
})

// 配色方案页一直有路由却没有任何入链（等于零入口的死页）。入口补在「工具」组、
// 紧随变更日志：这里从头部资源下拉点进去，断言落地页与标题；
// 同时它归「工具」而非资源区，站上去时头部「资源」按钮不该亮（同 /search、/weekly）。
test('工具组里有配色方案入口，点进去且不点亮资源按钮', async ({ page }) => {
  await page.goto('/articles')
  await page.locator('.nav-resource').click()
  const link = page.locator('.resource-panel').getByRole('link', { name: '配色方案' })
  await expect(link).toHaveAttribute('href', '/color-schemes')
  await link.click()
  await page.waitForURL('**/color-schemes')
  await expect(page.getByRole('heading', { name: '配色方案', level: 1 })).toBeVisible()
  await expect(page.locator('.nav-resource')).not.toHaveClass(/is-active/)
})

// 面包屑：资源页以前只有 /docs 有归属提示，其余十页进去就断了上下层。
// 断言「首页 / 资源 / 页名」三级都在，且末级是当前页（不再是链接）。
test('/faq 显示「首页 / 资源 / 问答」面包屑', async ({ page }) => {
  await page.goto('/faq')
  const crumb = page.locator('.page-hero .page-crumb')
  await expect(crumb).toBeVisible()
  await expect(crumb).toHaveAttribute('aria-label', '面包屑')
  await expect(crumb.locator('.page-crumb-link')).toHaveText(['首页'])
  await expect(crumb.locator('.page-crumb-mid')).toHaveText('资源')
  await expect(crumb.locator('.page-crumb-current')).toHaveText('问答')

  // 「首页」这一级真的能点回首页（面包屑不该只是装饰）。
  await crumb.getByRole('link', { name: '首页' }).click()
  await page.waitForURL('http://127.0.0.1:8091/')
})

// 长文滚到底部只剩评论区：这里补的「← 返回文章列表」必须真的落在正文末尾、
// 评论之前，而不是又缩回页首导航里（那样滚到底的读者根本看不见）。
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

test('footer keeps only the core entries and drops the link dump', async ({ page }) => {
  await page.goto('/')
  const footer = page.locator('.site-footer')
  // 页脚只做落款：品牌 + 文章/知识库/RSS（导航区正好 3 条），再加一条即说明 footer 又膨胀了。
  expect(await footer.locator('.footer-quiet-links a').count()).toBe(3)
  await expect(footer.getByRole('link', { name: '全部文章' })).toBeVisible()
  await expect(footer.getByRole('link', { name: '知识库' })).toBeVisible()

  // 长尾入口（书单影音 / 知识地图 / 资源库 / 关于）只在头部资源区，footer 不再倾倒。
  await expect(footer.getByRole('link', { name: '书单影音' })).toHaveCount(0)
  await expect(footer.getByRole('link', { name: '知识地图' })).toHaveCount(0)
  await expect(footer.getByRole('link', { name: '资源库' })).toHaveCount(0)
  await expect(footer.getByRole('link', { name: '关于本站' })).toHaveCount(0)
})
