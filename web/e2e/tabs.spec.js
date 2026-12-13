import { expect, test } from '@playwright/test'
import { login } from './helpers'

// T21 冒烟加固：Write/Me/Admin 巨型组件拆分后，逐 tab 直开 URL，
// 断言各面板特征元素渲染出来、首屏遮罩（.page-loading）已揭开（不卡死）。
//
// 注意：登录接口按客户端 IP 限流 20 次/5 分钟，core.spec.js 单独已用满额度；
// 服务端默认信任私网段的 X-Forwarded-For（见 config.TrustedProxyList），
// 这里给本 spec 的全部请求带上独立测试 IP，让新用例的登录落在另一个限流桶。
// TODO(临时方案): e2e 基建待改 storageState 复用登录态
test.use({ extraHTTPHeaders: { 'X-Forwarded-For': '10.21.21.21' } })

const adminTabs = [
  ['overview', '概览'],
  ['dashboard', '数据看板'],
  ['content', '内容管理'],
  ['categories', '分类管理'],
  ['series', '合集管理'],
  ['projects', '项目管理'],
  ['images', '图片管理'],
  ['media', '媒体管理'],
  ['requests', '阅读申请'],
  ['notices', '全站通知'],
  ['users', '用户与权限'],
  ['access', '注册与邀请'],
  ['storage', '图片存储'],
  ['ai', 'AI 摘要'],
  ['settings', '站点设置'],
  ['logs', '操作日志']
]

test('every admin tab renders its panel and clears the loading mask', async ({ page }) => {
  test.setTimeout(120_000)
  await login(page)
  for (const [key, heading] of adminTabs) {
    await page.goto(`/admin?tab=${key}`)
    await expect(page.getByRole('heading', { name: heading, exact: true }).first()).toBeVisible()
    await expect(page.locator('.page-loading')).toHaveCount(0)
  }
})

const meTabs = [
  ['profile', '资料设置'],
  ['security', '账号安全'],
  ['privacy', '隐私与消息'],
  ['articles', '我的文章'],
  ['docs', '我的文档'],
  ['favorites', '我的收藏'],
  ['history', '浏览历史'],
  ['requests', '我的阅读申请']
]

test('every me tab renders its panel and clears the loading mask', async ({ page }) => {
  test.setTimeout(90_000)
  await login(page)
  for (const [key, heading] of meTabs) {
    await page.goto(`/me?tab=${key}`)
    await expect(page.getByRole('heading', { name: heading, exact: true }).first()).toBeVisible()
    await expect(page.locator('.page-loading')).toHaveCount(0)
  }
})

test('the editor renders settings sidebar and writing pane after load', async ({ page }) => {
  await login(page)
  await page.goto('/write')
  await expect(page.locator('#editor-title')).toBeVisible()
  await expect(page.locator('.editor-fields-toggle')).toBeVisible()
  await expect(page.locator('.editor-toolbar button[title="二级标题"]')).toBeVisible()
  await expect(page.locator('textarea.editor-input')).toBeVisible()
  await expect(page.locator('.editor-preview')).toBeVisible()
  await expect(page.locator('.editor-foot')).toBeVisible()
  await expect(page.locator('.page-loading')).toHaveCount(0)
  // 收起/展开设置侧栏（壳层与侧栏拆分后的联动回归点）。
  await page.getByRole('button', { name: /收起设置/ }).click()
  await expect(page.locator('#editor-title')).toHaveCount(0)
  await page.getByRole('button', { name: /展开设置/ }).click()
  await expect(page.locator('#editor-title')).toBeVisible()
})

// T22 冒烟补测：publish 拆分（导入/发布设置/审校面板）后逐面板直开，
// 断言前两个面板渲染、首屏遮罩已揭开。
test('the publish assistant renders import and settings panels after load', async ({ page }) => {
  await login(page)
  await page.goto('/publish')
  await expect(page.getByRole('heading', { name: '1. 导入', exact: true })).toBeVisible()
  await expect(page.getByRole('heading', { name: '2. 发布设置', exact: true })).toBeVisible()
  await expect(page.locator('.page-loading')).toHaveCount(0)
})

// T6 导航收敛：移动菜单与桌面共用一份五项数组，且补上了「搜索」入口。
// 手机上没有桌面的搜索图标旁位，菜单就是唯一的常驻入口，必须能打开搜索浮层。
test('the mobile menu lists the main nav items, search, and highlights the current page', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 800 })
  await page.goto('/docs')
  await page.locator('.mobile-toggle').click()
  const nav = page.locator('.mobile-nav')
  await expect(nav).toBeVisible()

  // 主链顺序即信息架构：文章/知识库/项目/时间线/轨迹/观止/关于。
  // 只取主项（排除资源分组的 .mobile-link--sub）：合集 / 资源库这类长尾入口
  // 归在分组子标题下，不算主项。
  const labels = await nav.locator('.mobile-link:not(.mobile-link--sub)').allTextContents()
  const trimmed = labels.map((label) => label.trim())
  expect(trimmed.slice(0, 7)).toEqual(['搜索', '文章', '知识库', '项目', '时间线', '轨迹', '观止'])
  expect(trimmed).not.toContain('合集')
  expect(trimmed).not.toContain('文档')

  // 当前页高亮：/docs 只点亮「知识库」，不误亮其它项。
  await expect(nav.locator('.mobile-link.is-active')).toHaveCount(1)
  await expect(nav.locator('.mobile-link.is-active')).toHaveText('知识库')

  // 搜索项只开浮层、不改路由，且菜单随之收起。
  await nav.getByRole('button', { name: '搜索' }).click()
  await expect(page.locator('.command-panel')).toBeVisible()
  await expect(nav).toHaveCount(0)
  expect(new URL(page.url()).pathname).toBe('/docs')
})

test('登录后窄屏只在标签栏内部滚动，管理和个人页面不横溢', async ({ page }) => {
  await login(page)
  for (const path of ['/admin', '/me']) {
    await page.goto(path)
    await expect(page.locator('.me-nav')).toBeVisible()
    for (const width of [320, 390, 768, 901, 1081]) {
      await page.setViewportSize({ width, height: 844 })
      await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBe(width)
      if (width > 900) {
        const nav = page.locator('.primary-nav .nav-link').first()
        await expect(nav).toBeVisible()
        expect(await nav.evaluate(el => el.offsetHeight)).toBeLessThan(50)
      }
    }
  }
})
