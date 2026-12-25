import { expect, test } from '@playwright/test'
import { apiLogin, authHeader, login, loginHeadersWithIP } from './helpers'

// 登录接口按客户端 IP 限流 20 次 / 5 分钟，本文件有 22 次登录（页面表单 12 次 +
// 接口 10 次）。全落 127.0.0.1 同一个桶会在中后段撞线：登录页回一句
// 「操作过于频繁」，用例随后 30 秒超时（基线 HEAD 上同样会挂，不是本任务引入的）。
// 做法与 tabs/media/projects 一致：每次登录取一个测试私网 IP，各走各的桶
// （服务端默认信任私网段的 X-Forwarded-For）。
let ipSeq = 0
function nextIP() {
  ipSeq += 1
  return loginHeadersWithIP(`10.41.9.${ipSeq}`)
}

// 页面登录：X-Forwarded-For 挂在 page 上，login() 提交表单时才带着它。
async function loginFresh(page, username) {
  await page.setExtraHTTPHeaders(nextIP())
  await login(page, username)
}

// 接口登录：给 request 这一次登录单独一个 IP 桶。
function apiLoginFresh(request, username) {
  return apiLogin(request, username, nextIP())
}

test('resets scroll between pages and restores it on back', async ({ page }) => {
  await page.goto('/articles')
  await expect(page.locator('.doc-grid[aria-busy=false] .doc-card-title').last()).toBeVisible()
  await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight))
  const before = await page.evaluate(() => window.scrollY)
  expect(before).toBeGreaterThan(300)
  // 点当前视口里可见的卡片：若点顶部卡片，Playwright 会先把页面滚回顶部，
  // 「离开位置」就被自动化本身改写了，测不到真实恢复。
  await page.locator('.doc-card').last().click()
  await page.waitForURL(/\/articles\/\d+$/)
  await expect.poll(() => page.evaluate(() => window.scrollY)).toBeLessThan(20)
  await page.goBack()
  await page.waitForURL(/\/articles$/)
  await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(200)
})

test('login, open the user menu and log out', async ({ page }) => {
  await loginFresh(page)
  await page.locator('.avatar-button').click()
  await expect(page.getByRole('link', { name: /个人空间/ })).toBeVisible()
  await expect(page.getByRole('link', { name: '消息', exact: true })).toHaveCount(1)
  await expect(page.locator('.badge-holder[href="/messages"]')).toBeVisible()
  await page.getByRole('button', { name: '退出登录' }).click()
  await expect(page.locator('.nav-login')).toBeVisible()
})

test('write, publish and clean up an article', async ({ page, request }) => {
  const ownerToken = await apiLoginFresh(request)
  const title = `E2E 文章 ${Date.now()}`
  let docID = 0
  try {
    await loginFresh(page)
    await page.goto('/write')
    await expect(page.locator('#editor-title')).toBeVisible()
    await page.fill('#editor-title', title)
    await page.fill('.editor-input', '## 小标题\n\n这是端到端测试写入的正文。')
    await page.getByRole('button', { name: '发布', exact: true }).click()
    await page.waitForURL(/\/articles\/\d+$/)
    docID = Number(new URL(page.url()).pathname.split('/').pop())
    await expect(page.locator('h1').first()).toContainText(title)
    await expect(page.getByText('这是端到端测试写入的正文。', { exact: true })).toBeVisible()
  } finally {
    if (docID) {
      const res = await request.delete(`/api/docs/${docID}`, { headers: authHeader(ownerToken) })
      expect(res.ok()).toBeTruthy()
    }
  }
})

test('新建仅开放文章和文档，旧站点资料不再展示', async ({ page }) => {
  await loginFresh(page)
  await page.goto('/write?kind=faq')
  await expect(page.locator('.segmented--wrap button')).toHaveText(['文章', '文档'])
  await page.goto('/admin?tab=settings')
  await expect(page.locator('#setting-owner-github')).toBeVisible()
  await expect(page.locator('#setting-owner-bio, #setting-owner-email, #setting-owner-twitter, #setting-owner-since')).toHaveCount(0)
  await page.locator('#setting-owner-github').focus()
  await expect(page.locator('#setting-owner-github')).toBeFocused()
  await page.keyboard.press('Escape')
  await page.getByRole('heading', { name: '站点设置', exact: true }).first().click()
  await page.keyboard.press('?')
  const dialog = page.getByRole('dialog', { name: '快捷键' })
  await expect(dialog).toBeHidden()
})

test('private documents do not accept new access requests', async ({ page, request }) => {
  const ownerToken = await apiLoginFresh(request)
  const title = `E2E 私密文档 ${Date.now()}`
  const created = await request.post('/api/docs', {
    headers: authHeader(ownerToken),
    data: { kind: 'doc', title, content: '私密文档的正文。', status: 'published', private: true }
  })
  expect(created.status()).toBe(201)
  const docID = (await created.json()).doc.id
  try {
    await loginFresh(page, 'chen')
    await page.goto(`/docs/${docID}`)
    await expect(page.locator('.private-access-card')).toBeVisible()
    await expect(page.locator('.private-access-card')).toContainText('仅限已获授权的读者')
    await expect(page.getByRole('button', { name: '申请阅读' })).toHaveCount(0)
  } finally {
    const res = await request.delete(`/api/docs/${docID}`, { headers: authHeader(ownerToken) })
    expect(res.ok()).toBeTruthy()
  }
})

test('AI asks for a user supplied key before answering', async ({ page }) => {
  await loginFresh(page, 'chen')
  await page.goto('/ask')
  const input = page.locator('textarea')
  await expect(input).toBeVisible()
  await input.fill('这个站点怎么发布一篇文章？')
  const ask = page.getByRole('button', { name: '提问', exact: true })
  await expect(ask).toBeEnabled()
  await ask.click()
  await expect(page.getByText(/请先填写你自己的.*API Key/)).toBeVisible()
})

test('creates category and series in the editor and collapses settings', async ({ page, request }) => {
  const ownerToken = await apiLoginFresh(request)
  const suffix = Date.now()
  const categoryName = `分类${String(suffix).slice(-6)}`
  const seriesTitle = `E2E 合集 ${suffix}`
  try {
    await loginFresh(page)
    await page.goto('/write')
    await expect(page.locator('#editor-title')).toBeVisible()
    expect(await page.locator('select').count()).toBe(0)

    const categoryField = page.locator('.field').filter({ has: page.locator('#editor-category') })
    await categoryField.getByRole('button', { name: '+ 新建' }).click()
    await categoryField.locator('input[placeholder="新分类名称"]').fill(categoryName)
    await categoryField.getByRole('button', { name: '添加' }).click()
    await expect(page.locator('#editor-category')).toContainText(categoryName)

    // 渐进式披露：合集字段收在「更多设置」折叠区，先展开再操作。
    const disclosure = page.locator('details.disclosure-panel')
    if (!(await disclosure.getAttribute('open'))) {
      await disclosure.locator('summary').click()
    }
    const seriesField = page.locator('.field').filter({ has: page.locator('#editor-series') })
    await seriesField.getByRole('button', { name: '+ 新建' }).click()
    await seriesField.locator('input[placeholder="新合集名称"]').fill(seriesTitle)
    await seriesField.getByRole('button', { name: '添加' }).click()
    await expect(page.locator('#editor-series')).toContainText(seriesTitle)

    // 菜单是 fixed 定位、页面一滚就关：先把触发器滚进视口，再开菜单。
    await page.locator('#editor-category').scrollIntoViewIfNeeded()
    await page.locator('#editor-category').click()
    await expect(page.locator('.select-box-menu')).toBeVisible()
    await page.locator('.select-box-option').filter({ hasText: categoryName }).click()
    await expect(page.locator('.select-box-menu')).toHaveCount(0)

    await page.getByRole('button', { name: /收起设置/ }).click()
    await expect(page.locator('#editor-title')).toHaveCount(0)
    await page.getByRole('button', { name: /展开设置/ }).click()
    await expect(page.locator('#editor-title')).toBeVisible()
  } finally {
    const cats = await request.get('/api/categories')
    for (const item of (await cats.json()).items || []) {
      if (item.name === categoryName) {
        await request.delete(`/api/categories/${item.id}`, { headers: authHeader(ownerToken) })
      }
    }
    const series = await request.get('/api/series')
    for (const item of (await series.json()).items || []) {
      if (item.title === seriesTitle) {
        await request.delete(`/api/series/${item.id}`, { headers: authHeader(ownerToken) })
      }
    }
  }
})

test('asks AI with a document context', async ({ page, request }) => {
  const ownerToken = await apiLoginFresh(request)
  const title = `E2E AI 上下文 ${Date.now()}`
  const created = await request.post('/api/docs', {
    headers: authHeader(ownerToken),
    data: { kind: 'article', title, content: '这是给 AI 提问用的上下文正文。', status: 'published' }
  })
  expect(created.status()).toBe(201)
  const doc = (await created.json()).doc
  try {
    await loginFresh(page, 'chen')
    await page.goto(`/ask?doc=${doc.id}`)
    await expect(page.locator('.ask-context')).toContainText(title)
    await page.getByRole('button', { name: '取消' }).click()
    await expect(page.locator('.ask-context')).toHaveCount(0)
  } finally {
    const res = await request.delete(`/api/docs/${doc.id}`, { headers: authHeader(ownerToken) })
    expect(res.ok()).toBeTruthy()
  }
})

test('adjusts reading tools', async ({ page, request }) => {
  const ownerToken = await apiLoginFresh(request)
  const title = `E2E 阅读体验 ${Date.now()}`
  const created = await request.post('/api/docs', {
    headers: authHeader(ownerToken),
    data: { kind: 'article', title, content: '# 阅读测试\n\n这是阅读体验测试正文。', status: 'published' }
  })
  expect(created.status()).toBe(201)
  const doc = (await created.json()).doc
  try {
    await page.goto(`/articles/${doc.id}`)
    await expect(page.locator('.reading-tools')).toBeVisible()
    await expect(page.locator('.heading-anchor').first()).toBeAttached()
    const before = await page.locator('.prose').evaluate((el) => getComputedStyle(el).fontSize)
    await page.getByRole('button', { name: '增大字号' }).click()
    const after = await page.locator('.prose').evaluate((el) => getComputedStyle(el).fontSize)
    expect(after).not.toBe(before)
    // 行宽循环 标准→宽→窄：断言循环两档后文字列变窄（「宽」档在 1280 测试视口
    // 会被列宽钳住，只有窄档在所有视口都可见变化）。
    const widthBefore = await page.locator('.prose').evaluate((el) => Math.round(el.getBoundingClientRect().width))
    await page.getByRole('button', { name: /行宽/ }).click()
    await page.getByRole('button', { name: /行宽/ }).click()
    const widthAfter = await page.locator('.prose').evaluate((el) => Math.round(el.getBoundingClientRect().width))
    expect(widthAfter).toBeLessThan(widthBefore)
    await page.emulateMedia({ media: 'print' })
    expect(await page.locator('.skip-link').evaluate((el) => getComputedStyle(el).display)).toBe('none')
    expect(await page.locator('.print-watermark').evaluate((el) => getComputedStyle(el).display)).toBe('flex')
    await expect(page.locator('.print-watermark')).toContainText('原创')
    await page.emulateMedia({ media: 'screen' })
  } finally {
    const res = await request.delete(`/api/docs/${doc.id}`, { headers: authHeader(ownerToken) })
    expect(res.ok()).toBeTruthy()
  }
})

test('uses the site confirmation dialog for destructive actions', async ({ page, request }) => {
  const ownerToken = await apiLoginFresh(request)
  const title = `E2E 确认弹窗 ${Date.now()}`
  const created = await request.post('/api/docs', {
    headers: authHeader(ownerToken),
    data: { kind: 'article', title, content: '确认弹窗测试正文。', status: 'published' }
  })
  expect(created.status()).toBe(201)
  const doc = (await created.json()).doc
  try {
    await loginFresh(page, 'chen')
    await page.goto(`/articles/${doc.id}`)
    const field = page.getByRole('textbox', { name: '评论内容' })
    const publish = page.locator('.comment-form').getByRole('button', { name: '发布' })
    await expect(publish).toBeDisabled()
    await field.fill('  ')
    await expect(field).toBeFocused()
    await expect(publish).toBeDisabled()
    await field.fill('E2E 待删除评论')
    await expect(publish).toBeEnabled()
    await publish.click()
    await expect(publish).toBeDisabled()
    const comment = page.locator('.comment').filter({ hasText: 'E2E 待删除评论' }).first()
    await expect(comment).toBeVisible()
    await comment.getByRole('button', { name: '删除' }).click()
    await expect(page.locator('.confirm-panel')).toBeVisible()
    await page.locator('.confirm-panel').getByRole('button', { name: '取消' }).click()
    await expect(comment).toBeVisible()
    await comment.getByRole('button', { name: '删除' }).click()
    await page.locator('.confirm-panel .confirm-danger').click()
    await expect(comment).toHaveCount(0)
    const favorite = page.locator('.sheet-actions button').filter({ hasText: '收藏' })
    await favorite.click()
    await expect(favorite).toHaveAttribute('aria-pressed', 'true')
    await page.goto('/me?tab=favorites')
    const row = page.locator('.content-row').filter({ hasText: title })
    await expect(row).toBeVisible()
    await expect(page.locator('.folder-tools, .folder-select')).toHaveCount(0)
    await row.getByRole('button', { name: '取消收藏' }).click()
    await expect(page.locator('.confirm-panel')).toHaveCount(0)
    await expect(page.locator('.content-list, .empty-state').first()).toBeVisible()
    await expect(row).toHaveCount(0)
    await page.getByRole('button', { name: '撤销', exact: true }).click()
    await expect(row).toBeVisible()
    await row.getByRole('button', { name: '取消收藏' }).click()
    await expect(row).toHaveCount(0)
    await page.reload()
    await expect(page.getByRole('heading', { name: '我的收藏' })).toBeVisible()
    await expect(row).toHaveCount(0)
  } finally {
    const res = await request.delete(`/api/docs/${doc.id}`, { headers: authHeader(ownerToken) })
    expect(res.ok()).toBeTruthy()
  }
})

test('opens AI summary settings in the admin panel', async ({ page }) => {
  await loginFresh(page)
  await page.goto('/admin?tab=ai')
  await expect(page.getByRole('heading', { name: 'AI 摘要' })).toBeVisible()
  await expect(page.locator('#ai-summary-provider')).toBeVisible()
  await page.locator('#ai-summary-provider').click()
  await expect(page.locator('.select-box-menu')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.locator('.select-box-menu')).toHaveCount(0)
})

test('shows the current login session in account security', async ({ page }) => {
  await loginFresh(page)
  await page.goto('/me?tab=security')
  await expect(page.getByRole('heading', { name: '登录设备' })).toBeVisible()
  await expect(page.locator('.session-row').first()).toBeVisible()
  await expect(page.getByText('当前设备', { exact: true })).toBeVisible()
})

async function openRealtimePage(page, path) {
  await page.addInitScript(() => {
    window.addEventListener('folio:ws', event => {
      if (event.detail.type === 'ready') window.socketReady = true
    })
  })
  await page.goto(path)
  await page.waitForFunction(() => window.socketReady)
}

test('receives a new DM in real time over the app-level websocket', async ({ page, request }) => {
  await loginFresh(page, 'chen')
  await openRealtimePage(page, '/messages?tab=messages&with=weijia')
  await expect(page.locator('.thread-compose textarea')).toBeVisible()
  const senderToken = await apiLoginFresh(request)
  const text = `实时私信 ${Date.now()}`
  const res = await request.post('/api/messages/with/chen', { headers: authHeader(senderToken), data: { content: text } })
  expect(res.status()).toBe(201)
  await expect(page.locator('.message').last().locator('.message-bubble')).toHaveText(text)
})

test('increments the unread badge in real time when an article gets liked', async ({ page, request }) => {
  // 建文档需要创作角色（StaffOnly），演示站里 lin 是管理员且与 weijia 已有会话。
  const authorToken = await apiLoginFresh(request, 'lin')
  const created = await request.post('/api/docs', {
    headers: authHeader(authorToken),
    data: { kind: 'article', title: `E2E 实时点赞 ${Date.now()}`, content: '用来验证实时通知角标的文章。', status: 'published' }
  })
  expect(created.status()).toBe(201)
  const docID = (await created.json()).doc.id
  try {
    // 先清掉演示数据给 lin 的未读，让角标断言变成纯粹的“0 → 1”。
    await request.get('/api/messages/with/weijia', { headers: authHeader(authorToken) })
    await request.post('/api/notifications/read', { headers: authHeader(authorToken) })
    const inbox = await (await request.get('/api/inbox', { headers: authHeader(authorToken) })).json()
    expect(inbox.messages + inbox.notifications).toBe(0)

    await loginFresh(page, 'lin')
    await openRealtimePage(page, '/')
    await expect(page.locator('.nav-badge')).toHaveCount(0)

    const weijiaToken = await apiLoginFresh(request)
    const like = await request.post(`/api/docs/${docID}/like`, { headers: authHeader(weijiaToken) })
    expect(like.status()).toBe(200)
    // 角标只可能来自 WS 推送（60 秒兜底轮询还没到、期间没有路由切换）。
    await expect(page.locator('.nav-badge')).toHaveText('1', { timeout: 8000 })
  } finally {
    await request.delete(`/api/docs/${docID}`, { headers: authHeader(authorToken) })
  }
})

// T6 Step 5：404 是死路，但也是最需要「继续走」的一页。
// 搜索框回车必须直接落到 /search?q=…（而不是回首页再找搜索框），
test('the not found page offers search and lands on the search results', async ({ page }) => {
  await page.goto('/no-such-page-for-e2e')
  await expect(page.locator('.notfound-page')).toBeVisible()
  const box = page.locator('.notfound-page input[type="search"]')
  await expect(box).toBeVisible()
  await expect(page.locator('.notfound-page').getByRole('link', { name: '项目' })).toBeVisible()
  await expect(page.locator('.notfound-page').getByRole('link', { name: '时间线' })).toHaveCount(0)

  await box.fill('手绘')
  await box.press('Enter')
  await page.waitForURL(/\/search\?q=/)
  const url = new URL(page.url())
  expect(url.pathname).toBe('/search')
  expect(url.searchParams.get('q')).toBe('手绘')
})

test.describe('404 移动端次要链接', () => {
  test.use({ viewport: { width: 390, height: 844 } })

  test('剩余两个按钮等宽并排', async ({ page }) => {
    await page.goto('/no-such-page-for-e2e')
    const buttons = page.locator('.notfound-page .hero-actions .btn')
    await expect(buttons).toHaveCount(2)

    const boxes = []
    for (let i = 0; i < 2; i += 1) boxes.push(await buttons.nth(i).boundingBox())
    const [first, second] = boxes
    expect(Math.abs(first.y - second.y)).toBeLessThan(2)
    expect(Math.abs(first.width - second.width)).toBeLessThan(2)
  })
})

test('个人主页、私人收藏和文字私信', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await loginFresh(page, 'chen')
  await page.goto('/u/weijia')
  await expect(page.locator('.profile-body .tabs button')).toHaveCount(2)
  await expect(page.locator('.profile-banner')).toHaveCount(0)
  for (const width of [1440, 320, 390]) {
    await page.setViewportSize({ width, height: 844 })
    const nav = await page.locator('.site-header').boundingBox()
    const head = await page.locator('.profile-head').boundingBox()
    const gap = head.y - nav.y - nav.height
    expect(gap).toBeGreaterThan(0)
    expect(gap).toBeLessThan(80)
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
  }
  await expect(page.locator('.profile-page')).not.toContainText(/关注|粉丝列表|公开收藏夹/)
  await page.locator('.profile-actions').getByText('私信').click()
  const box = page.getByRole('textbox', { name: '私信内容' })
  await expect(box).toBeVisible()
  await expect(page.locator('.thread-compose input[type=file], .compose-emoji-wrap, .compose-status')).toHaveCount(0)
  const send = page.locator('.thread-compose button[type=submit]')
  await expect(send).toBeDisabled()
  await box.focus()
  await expect(box).toBeFocused()
  await box.fill('文字私信')
  await box.dispatchEvent('keydown', { key: 'Enter', isComposing: true })
  await expect(box).toHaveValue('文字私信')
  await box.press('Shift+Enter')
  await box.pressSequentially('OK')
  await expect(send).toBeEnabled()
  await box.press('Enter')
  await expect(box).toHaveValue('')
  await expect(page.locator('.message-bubble').last()).toContainText('文字私信')
  await page.goto('/me?tab=privacy')
  await expect(page.getByText('允许接收私信')).toBeVisible()
  await expect(page.locator('.settings-switches')).not.toContainText(/关注|粉丝|收藏夹|邮件通知/)
  await page.goto('/me?tab=favorites')
  await expect(page.getByRole('heading', { name: '我的收藏' })).toBeVisible()
})

test('旧终端偏好过渡到深色，快捷键不再触发彩蛋', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('folio.theme', 'terminal'))
  await page.goto('/articles')
  const root = page.locator('html')
  await expect(root).toHaveAttribute('data-theme', 'dark')
  for (const key of ['ArrowUp','ArrowUp','ArrowDown','ArrowDown','ArrowLeft','ArrowRight','ArrowLeft','ArrowRight','b','a']) await page.keyboard.press(key)
  await expect(root).toHaveAttribute('data-theme', 'dark')
  await expect(page.locator('.developer-card')).toHaveCount(0)
  for (const theme of ['light','dark']) {
    await page.locator('.theme-toggle').click()
    await expect(root).toHaveAttribute('data-theme', theme)
  }
})
