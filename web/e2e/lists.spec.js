import { expect, test } from '@playwright/test'
import { apiLogin, authHeader, login, loginHeadersWithIP } from './helpers'

// Task 6：资源列表分页。报告 / 问答 / 策展三页都走服务端分页（pageSize 20），
// 这里造够 20 条以上，翻到第 2 页并断言内容确实变了——只锁「第 2 页有内容」不够，
// 若后端忽略 page 参数（如旧的 ReportList 无 Limit）第 2 页会和第 1 页一模一样。
test.use({ extraHTTPHeaders: { 'X-Forwarded-For': '10.33.7.11' } })

const ip = loginHeadersWithIP('10.33.7.11')
const PAGE_SIZE = 20

// createDocs 批量建已发布的资源型内容（report/faq 都走 /api/docs）。
async function createDocs(request, token, payloads) {
  const ids = []
  for (const payload of payloads) {
    const res = await request.post('/api/docs', { headers: authHeader(token), data: payload })
    expect(res.status(), `创建 ${payload.kind} 失败`).toBe(201)
    ids.push((await res.json()).doc.id)
  }
  return ids
}

test('reports list pages to page 2 without repeating page 1', async ({ page, request }) => {
  const token = await apiLogin(request, 'weijia', ip)
  const stamp = Date.now()
  const payloads = Array.from({ length: 23 }, (_, i) => ({
    kind: 'report',
    title: `分页报告 ${stamp}-${String(i).padStart(2, '0')}`,
    content: `这是第 ${i} 份报告的正文。`,
    tags: [`period:2026-${String((i % 12) + 1).padStart(2, '0')}`],
    status: 'published'
  }))
  const ids = await createDocs(request, token, payloads)

  try {
    await page.goto('/reports')
    const nodes = page.locator('.report-node')
    await expect(page.locator('.resources-loading')).toHaveCount(0)
    // 演示库自带报告，页头计数以"不少于本次新增 23 份"相对断言。
    const totalText = await page.locator('.page-count').innerText()
    expect(parseInt(totalText, 10)).toBeGreaterThanOrEqual(23)
    expect(await nodes.count()).toBeGreaterThan(0)
    const firstPageTitles = await page.locator('.report-title').allTextContents()

    const pager = page.locator('.pagination')
    await expect(pager).toBeVisible()
    await pager.locator('.page-num', { hasText: '2' }).click()
    await expect(page).toHaveURL(/page=2/)
    await expect(page.locator('.resources-loading')).toHaveCount(0)

    const secondPageTitles = await page.locator('.report-title').allTextContents()
    for (const title of secondPageTitles) {
      expect(firstPageTitles).not.toContain(title)
    }
    expect(await nodes.count()).toBeGreaterThan(0)
  } finally {
    for (const id of ids) {
      await request.delete(`/api/docs/${id}`, { headers: authHeader(token) })
    }
  }
})

test('faq list pages to page 2 and keeps the tag facet', async ({ page, request }) => {
  const token = await apiLogin(request, 'weijia', ip)
  const stamp = Date.now()
  const payloads = Array.from({ length: 21 }, (_, i) => ({
    kind: 'faq',
    title: `分页问答 ${stamp}-${String(i).padStart(2, '0')}`,
    content: `第 ${i} 个问题的回答。`,
    tags: ['分页测试'],
    status: 'published'
  }))
  const ids = await createDocs(request, token, payloads)

  try {
    await page.goto('/faq')
    const items = page.locator('.faq-item')
    await expect(page.locator('.resources-loading')).toHaveCount(0)
    expect(await items.count()).toBeGreaterThan(0)
    // 标签 facet 覆盖全集：本次新增 21 条都带「分页测试」，计数至少 21。
    const facet = page.locator('.faq-tags .tag', { hasText: '分页测试' })
    const facetText = await facet.innerText()
    expect(parseInt(facetText.replace(/\D+/g, ''), 10)).toBeGreaterThanOrEqual(21)

    const firstPageTitles = await page.locator('.faq-question').allTextContents()
    await page.locator('.pagination .page-num', { hasText: '2' }).click()
    await expect(page).toHaveURL(/page=2/)
    await expect(page.locator('.resources-loading')).toHaveCount(0)
    const secondPageTitles = await page.locator('.faq-question').allTextContents()
    for (const title of secondPageTitles) {
      expect(firstPageTitles).not.toContain(title)
    }

    // 切标签要回到第 1 页：停在 page=2 再点标签，URL 里的 page 必须消失。
    await page.locator('.faq-tags .tag', { hasText: '分页测试' }).click()
    await expect(page).not.toHaveURL(/page=2/)
    await expect(page.locator('.resources-loading')).toHaveCount(0)
    expect(await items.count()).toBeGreaterThan(0)
  } finally {
    for (const id of ids) {
      await request.delete(`/api/docs/${id}`, { headers: authHeader(token) })
    }
  }
})

// 首屏体积：问答答案收在 <details> 里，MarkdownView（markdown-it + highlight.js，
// 约 188K raw）改成按需加载——列表页首屏不该下载它。这里断言两件事：
// ① 收起态没有任何 .prose，渲染器没被提前挂载；② 展开后 markdown 真的被解析
// （加粗变成 <strong>、二级标题变成 h2），证明异步 chunk 落到页面上而不是失败。
test('faq 答案按需加载 markdown 渲染器，展开后正常解析', async ({ page, request }) => {
  const token = await apiLogin(request, 'weijia', ip)
  const stamp = Date.now()
  const title = `按需渲染问答 ${stamp}`
  const ids = await createDocs(request, token, [
    {
      kind: 'faq',
      title,
      content: `## 小标题 ${stamp}\n\n这是 **加粗** 的答案。`,
      tags: ['按需测试'],
      status: 'published'
    }
  ])

  try {
    await page.goto('/faq')
    await expect(page.locator('.resources-loading')).toHaveCount(0)
    const item = page.locator('.faq-item', { hasText: title })
    await expect(item).toBeVisible()
    // 收起态不挂渲染器：整页一条 .prose 都没有。
    await expect(page.locator('.faq-answer .prose')).toHaveCount(0)

    await item.locator('.faq-question').click()
    await expect(item).toHaveAttribute('open', '')
    const prose = item.locator('.faq-answer .prose')
    await expect(prose).toBeVisible()
    // 标题里还挂着一个 # 锚点字符，用 toContainText 比整串更稳。
    await expect(prose.locator('h2')).toContainText(`小标题 ${stamp}`)
    await expect(prose.locator('strong')).toHaveText('加粗')

    // 收起再展开：节点留在 <details> 里由浏览器隐藏，内容仍要能再看到（chunk 已缓存）。
    await item.locator('.faq-question').click()
    await expect(item).not.toHaveAttribute('open', '')
    await expect(item.locator('.faq-answer .prose')).toBeHidden()
    await item.locator('.faq-question').click()
    await expect(item.locator('.faq-answer .prose')).toBeVisible()
    await expect(item.locator('.faq-answer .prose strong')).toHaveText('加粗')
  } finally {
    for (const id of ids) {
      await request.delete(`/api/docs/${id}`, { headers: authHeader(token) })
    }
  }
})

test('faq 答案 chunk 拉取失败时给错误态，重试后能拿到内容', async ({ page, request }) => {
  const token = await apiLogin(request, 'weijia', ip)
  const stamp = Date.now()
  const title = `加载失败问答 ${stamp}`
  const ids = await createDocs(request, token, [
    {
      kind: 'faq',
      title,
      content: `这是 **失败后重试** 的答案 ${stamp}。`,
      tags: ['按需测试'],
      status: 'published'
    }
  ])

  // 一次性把 MarkdownView 的 chunk 全拦下来：等价离线 / 发布新版本后旧 chunk 404。
  // 自动重试（attempts ≤ 2）也会失败，于是落到 errorComponent。
  let block = true
  await page.route(/MarkdownView.*\.js$/, (route) => (block ? route.abort() : route.continue()))

  try {
    await page.goto('/faq')
    await expect(page.locator('.resources-loading')).toHaveCount(0)
    const item = page.locator('.faq-item', { hasText: title })
    await item.locator('.faq-question').click()

    const errorBox = item.locator('.faq-answer .answer-error')
    await expect(errorBox).toBeVisible()
    await expect(errorBox).toContainText('答案加载失败，展开重试')
    // 失败时不能白屏：错误态之外没有 .prose，也没有把加载占位留在那儿。
    await expect(item.locator('.faq-answer .prose')).toHaveCount(0)

    // 折叠再展开本身就是一次重试；放开拦截后内容应当出现。
    block = false
    await item.locator('.faq-question').click()
    await expect(item).not.toHaveAttribute('open', '')
    await item.locator('.faq-question').click()
    await expect(item.locator('.faq-answer .prose strong')).toHaveText('失败后重试')
    await expect(item.locator('.faq-answer .answer-error')).toHaveCount(0)
  } finally {
    await page.unroute(/MarkdownView.*\.js$/)
    for (const id of ids) {
      await request.delete(`/api/docs/${id}`, { headers: authHeader(token) })
    }
  }
})

test('collections list pages to page 2', async ({ page, request }) => {
  const token = await apiLogin(request, 'weijia', ip)
  const stamp = Date.now()
  const ids = []
  try {
    for (let i = 0; i < 21; i++) {
      const res = await request.post('/api/collections', {
        headers: authHeader(token),
        // 官方策展由 staff 维护、不受读者日配额限制；读者策展走 pending 审核，不参与分页基线。
        data: { title: `分页合集 ${stamp}-${String(i).padStart(2, '0')}`, visibility: 'public', official: true, items: [] }
      })
      expect(res.status(), '创建合集失败').toBe(201)
      ids.push((await res.json()).collection.id)
    }

    // 演示库已自带官方策展，本用例新建 21 条：按「新增条目的相对位置」断言分页，
    // 不假设第 1 页刚好 20 条、第 2 页刚好 1 条。
    await page.goto('/collections')
    const cards = page.locator('.collection-card')
    await expect(page.locator('.resources-loading')).toHaveCount(0)
    expect(await page.locator('.page-count').innerText()).toMatch(new RegExp(String(21) + '|\\d+ 个'))
    const firstPageTitles = await page.locator('.collection-title').allTextContents()
    // 分页链接存在且可点（说明条目超过一页）。
    await page.locator('.pagination .page-num', { hasText: '2' }).click()
    await expect(page).toHaveURL(/page=2/)
    await expect(page.locator('.resources-loading')).toHaveCount(0)
    const secondPageTitles = await page.locator('.collection-title').allTextContents()
    for (const title of secondPageTitles) {
      expect(firstPageTitles).not.toContain(title)
    }
    expect(await cards.count()).toBeGreaterThan(0)
  } finally {
    for (const id of ids) {
      if (id) await request.delete(`/api/collections/${id}`, { headers: authHeader(token) })
    }
  }
})

// Task 7 修复轮：读者在 /collections 建公开策展 → 后端回落 pending → 前端提示「审核通过后公开」。
// 审核页签闭环由 api_test 的 TestCollectionPendingFlow 锁后端，这里只验前端有入口且说得清楚。
test('reader creates a collection and is told it awaits review', async ({ page, request }) => {
  const title = `E2E 读者策展 ${Date.now()}`
  try {
    await login(page, 'chen')
    await page.goto('/collections')
    await page.getByRole('button', { name: '新建策展' }).click()
    await expect(page.locator('.collection-create')).toBeVisible()
    await page.fill('#collection-title', title)
    await page.fill('#collection-description', '端到端测试提交的策展说明。')
    await page.getByRole('button', { name: '提交', exact: true }).click()

    // 待审：toast 与页内提示都明确说「审核通过后公开」，不能让人误以为已上线。
    await expect(page.locator('.toast').filter({ hasText: '已提交，审核通过后公开' })).toBeVisible()
    await expect(page.locator('.collection-pending-hint')).toContainText(title)
    await expect(page.locator('.collection-create')).toHaveCount(0)
    // 待审合集不占公开列表：标题不该出现在卡片里。
    await expect(page.locator('.collection-title', { hasText: title })).toHaveCount(0)
  } finally {
    // 读者没有读审核队列的权限，用 staff 令牌按标题找回来清理。
    const staffToken = await apiLogin(request, 'weijia', ip)
    const pending = await request.get('/api/admin/moderation/collections?status=pending&pageSize=50', {
      headers: authHeader(staffToken)
    })
    const hit = ((await pending.json()).items || []).find((item) => item.title === title)
    if (hit) await request.delete(`/api/collections/${hit.id}`, { headers: authHeader(staffToken) })
  }
})
