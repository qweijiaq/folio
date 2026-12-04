import { expect, test } from '@playwright/test'

// 入口收编守卫：全站 20 来个资源入口不再堆在 footer，统一走头部「资源」下拉
// （桌面 hover/点击）与移动菜单分组。这里断言的是「入口在哪、能不能开合」，
// 具体清单归属由 web/src/data/siteMenu.test.js 保证。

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

test('footer keeps only the core entries and drops the link dump', async ({ page }) => {
  await page.goto('/')
  const firstCol = page.locator('.footer-col').first()
  // 未登录态精确 6 条：核心五链 + RSS 一条；上浮即说明 footer 又在膨胀。
  expect(await firstCol.locator('a').count()).toBe(6)
  await expect(firstCol.getByRole('link', { name: '全部文章' })).toBeVisible()
  await expect(firstCol.getByRole('link', { name: '关于本站' })).toBeVisible()

  // 长尾入口（书单影音 / 知识地图 / 资源库）只在头部资源区，footer 不再倾倒。
  const footer = page.locator('.site-footer')
  await expect(footer.getByRole('link', { name: '书单影音' })).toHaveCount(0)
  await expect(footer.getByRole('link', { name: '知识地图' })).toHaveCount(0)
  await expect(footer.getByRole('link', { name: '资源库' })).toHaveCount(0)
})
