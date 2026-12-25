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
  ['dashboard', '阅读统计'],
  ['content', '内容管理'],
  ['categories', '分类管理'],
  ['series', '合集管理'],
  ['projects', '项目管理'],
  ['images', '图片列表'],
  ['attachments', '附件'],
  ['requests', '阅读申请'],
  ['users', '用户列表'],
  ['access', '注册设置'],
  ['invites', '邀请记录'],
  ['system', '系统状态'],
  ['storage', '图片存储'],
  ['ai', 'AI 摘要'],
  ['settings', '站点设置'],
  ['logs', '操作日志']
]

test('every admin tab renders its panel and clears the loading mask', async ({ page }) => {
  test.setTimeout(120_000)
  await login(page)
  await page.goto('/admin')
  const nav = page.getByRole('navigation', { name: '后台分区' })
  await expect(nav).not.toContainText(/勘误处理|AI 反馈|全站通知/)
  await expect(nav).not.toContainText('概览')
  await expect(page.getByRole('heading', { name: '内容管理', exact: true }).first()).toBeVisible()
  await expect(nav.getByRole('button')).toHaveCount(6)
  await page.goto('/admin?tab=overview')
  await expect(page).toHaveURL(/tab=content/)
  for (const [key, heading] of adminTabs) {
    await page.goto(`/admin?tab=${key}`)
    await expect(page.getByRole('heading', { name: heading, exact: true }).first()).toBeVisible()
    await expect(page.locator('.page-loading')).toHaveCount(0)
  }
})

const meTabs = [
  ['profile', '个人资料'],
  ['security', '账号安全'],
  ['privacy', '隐私与消息'],
  ['favorites', '我的收藏'],
  ['history', '浏览历史'],
  ['requests', '我的阅读申请']
]

test('every me tab renders its panel and clears the loading mask', async ({ page }) => {
  test.setTimeout(90_000)
  await login(page)
  await page.goto('/me?tab=docs')
  await expect(page).toHaveURL(/admin.*kind=doc.*mine=1/)
  await expect(page.getByRole('combobox', { name: '内容范围' })).toContainText('我的内容')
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

test('旧发布助手进入写作导入，单篇直接回填编辑器', async ({ page }) => {
  await login(page)
  await page.goto('/publish')
  await expect(page).toHaveURL(/write.*import=1/)
  await expect(page.getByRole('heading', { name: '导入内容', exact: true })).toBeVisible()
  await page.locator('#publish-file').setInputFiles({ name: 'note.md', mimeType: 'text/markdown', buffer: Buffer.from('# 春日手记\n\n正文内容') })
  await page.getByRole('button', { name: '导入编辑器' }).click()
  await expect(page.locator('.editor-input')).toHaveValue(/正文内容/)
  await expect(page.locator('#editor-title')).toHaveValue('春日手记')
  await expect(page.getByRole('button', { name: '导入', exact: true })).toBeDisabled()
  await expect(page.getByText(/AI 审校|Markdown 排版/)).toHaveCount(0)
  await expect(page.locator('.page-loading')).toHaveCount(0)
})

// T6 导航收敛：移动菜单与桌面共用一份五项数组，且补上了「搜索」入口。
// 手机上没有桌面的搜索图标旁位，菜单就是唯一的常驻入口，必须能打开搜索浮层。
test('the mobile menu lists the main nav items, search, and highlights the current page', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 800 })
  await page.goto('/docs')
  await expect(page).toHaveURL(/\/docs\/\d+$/)
  const docPath = new URL(page.url()).pathname
  await page.locator('.mobile-toggle').click()
  const nav = page.locator('.mobile-nav')
  await expect(nav).toBeVisible()

  const labels = await nav.locator('.mobile-link:not(.mobile-link--sub)').allTextContents()
  const trimmed = labels.map((label) => label.trim())
  expect(trimmed).toEqual(['搜索', '文章', '知识库', '登录'])
  expect(trimmed).not.toContain('文档')

  // 当前页高亮：/docs 只点亮「知识库」，不误亮其它项。
  await expect(nav.locator('.mobile-link.is-active')).toHaveCount(1)
  await expect(nav.locator('.mobile-link.is-active')).toHaveText('知识库')

  // 搜索项只开浮层、不改路由，且菜单随之收起。
  await nav.getByRole('button', { name: '搜索' }).click()
  await expect(page.locator('.command-panel')).toBeVisible()
  await expect(nav).toHaveCount(0)
  expect(new URL(page.url()).pathname).toBe(docPath)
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

test('ZIP 分章导入中断后只重试未完成章节，图片路径已替换', async ({ page }) => {
  await login(page)
  const { default: JSZip } = await import('jszip')
  const zip = new JSZip()
  zip.file('chapters/10.md', '# 第二章\n\n正文二')
  zip.file('chapters/2.md', '# 第一章\n\n![图](../images/photo.png)')
  zip.file('images/photo.png', 'test')
  await page.route('**/api/images', route => route.fulfill({ json: { image: { url: '/uploads/photo.png' } } }))
  const sent = []
  await page.route('**/api/docs', async route => {
    if (route.request().method() !== 'POST') return route.continue()
    const body = route.request().postDataJSON()
    sent.push(body)
    if (sent.length === 2) return route.fulfill({ status: 500, json: { error: '模拟中断' } })
    return route.fulfill({ status: 201, json: { doc: { id: sent.length } } })
  })
  await page.goto('/write?kind=doc')
  await page.getByRole('button', { name: '导入', exact: true }).click()
  await page.locator('#publish-file').setInputFiles({
    name: 'book.zip', mimeType: 'application/zip', buffer: await zip.generateAsync({ type: 'nodebuffer' })
  })
  await page.locator('#editor-tags').fill('古典，阅读，古典')
  await page.locator('#editor-tags').press('Enter')
  await page.getByRole('button', { name: '确认批量导入' }).click({ timeout: 5000 })
  await page.locator('.confirm-panel .btn-primary').click()
  await page.getByRole('button', { name: '从第 2 章重试', exact: true }).click({ timeout: 5000 })
  await page.locator('.confirm-panel .btn-primary').click()
  await expect(page).toHaveURL(/admin.*kind=doc/)
  expect(sent.map(item => item.title)).toEqual(['第一章', '第二章', '第二章'])
  expect(sent[0].content).toContain('](/uploads/photo.png)')
  expect(sent[0].tags).toEqual(['古典', '阅读'])
  expect(sent[1].dedupe).toEqual(sent[2].dedupe)
  expect(sent.every(item => item.kind === 'doc' && item.status === 'draft')).toBe(true)
})

test('搜索可切换到 AI，保留关键词且不自动发送问题', async ({ page }) => {
  await login(page)
  const requests = []
  page.on('request', req => { if (req.url().includes('/api/ai/ask')) requests.push(req.url()) })
  await page.goto('/search?q=Vue')
  await page.getByRole('link', { name: 'AI 回答', exact: true }).click()
  await expect(page.locator('#ask-question')).toHaveValue('Vue')
  await page.getByRole('link', { name: '搜索结果', exact: true }).click()
  await expect(page.locator('.search-form input')).toHaveValue('Vue')
  expect(requests).toHaveLength(0)
})

test('小屏私信列表完整显示时间和未读数，进入对话后可返回', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 720 })
  await login(page)
  await page.goto('/messages?tab=messages')
  const first = page.locator('.conv-item').first()
  await expect(first.locator('time')).toBeInViewport({ ratio: 1 })
  await expect(page.locator('.thread-panel')).toBeHidden()
  const bounds = await page.locator('.conv-panel').boundingBox()
  expect(bounds.x + bounds.width).toBeLessThanOrEqual(320)
  await first.click()
  await expect(page.locator('.conv-panel')).toBeHidden()
  await page.getByRole('button', { name: '返回会话列表' }).click()
  await expect(first).toBeVisible()
})
