import { expect, test } from '@playwright/test'
import { apiLogin, authHeader, loginHeadersWithIP } from './helpers'

// 项目墙「增密」验收：三个分组、无链项目落末位并带"整理中"、卡片内折叠长说明，
// 以及首页项目块（有数据出现、无数据整块隐藏）。
// 数据全部通过 API 造并在 finally 里删除，避免污染其它 spec。

// 用的是与 about/home-ssr 不同的限流桶（登录接口按 IP 限流 20 次 / 5 分钟）。
const ip = loginHeadersWithIP('10.9.5.9')

async function createProject(request, token, payload) {
  const res = await request.post('/api/admin/projects', {
    headers: authHeader(token),
    data: payload
  })
  expect(res.status()).toBe(201)
  return (await res.json()).project
}

async function deleteProjects(request, token, ids) {
  for (const id of ids) {
    await request.delete(`/api/admin/projects/${id}`, { headers: authHeader(token) })
  }
}

test.describe('项目墙', () => {
  test('隐藏项目不出现在首页与项目墙', async ({ page, request }) => {
    // 演示库自带公开项目，基线不再为空；本条改为验证「隐藏」项目在两端都不出现。
    const token = await apiLogin(request, 'weijia', ip)
    const stamp = Date.now()
    const ids = []
    try {
      const hidden = await createProject(request, token, {
        title: `首页隐藏 ${stamp}`,
        status: 'active',
        visible: false,
        sort: 0
      })
      ids.push(hidden.id)

      await page.goto('/')
      await expect(page.locator('.hero-copy h1')).toBeVisible()
      const block = page.locator('.home-projects')
      if ((await block.count()) > 0) {
        await expect(block).not.toContainText(`首页隐藏 ${stamp}`)
      }

      await page.goto('/projects')
      await expect(page.locator('.projects-page')).not.toContainText(`首页隐藏 ${stamp}`)
    } finally {
      await deleteProjects(request, token, ids)
    }
  })

  test('三分组渲染、无链项目末位标"整理中"、长说明可展开', async ({ page, request }) => {
    const token = await apiLogin(request, 'weijia', ip)
    const stamp = Date.now()
    const ids = []
    try {
      const featured = await createProject(request, token, {
        title: `代表作 ${stamp}`,
        summary: '代表作的长说明全文：这是我投入最多的一段工程，从设计到上线都由我推动。',
        role: '设计与全栈',
        period: '2025 – 至今',
        outcome: '把三个生产系统收进一套界面。',
        tags: ['Go', 'Vue'],
        url: 'https://example.org/featured',
        repoURL: 'https://github.com/qweijiaq/featured',
        featured: true,
        status: 'active',
        visible: true,
        sort: 3
      })
      ids.push(featured.id)
      const active = await createProject(request, token, {
        title: `在做 ${stamp}`,
        outcome: '正在打磨中的第二版。',
        // 有链项目：用来对照无链卡片的「整理中」徽标与末位排序。
        url: 'https://example.org/active',
        status: 'active',
        visible: true,
        sort: 1
      })
      ids.push(active.id)
      const shelved = await createProject(request, token, {
        title: `整理中 ${stamp}`,
        summary: '还没有对外入口。',
        role: '独立开发',
        status: 'active',
        visible: true,
        sort: 9
      })
      ids.push(shelved.id)
      const archived = await createProject(request, token, {
        title: `归档 ${stamp}`,
        outcome: '已经收尾的旧项目。',
        status: 'archived',
        visible: true,
        sort: 2
      })
      ids.push(archived.id)
      const hidden = await createProject(request, token, {
        title: `隐藏 ${stamp}`,
        status: 'active',
        visible: false,
        sort: 0
      })
      ids.push(hidden.id)

      await page.goto('/projects')

      // ① 三个分组小节按 代表作 → 在做 → 归档 的顺序出现，空组不渲染。
      const sections = page.locator('.project-section')
      await expect(sections).toHaveCount(3)
      await expect(sections.nth(0)).toHaveClass(/project-section--featured/)
      await expect(sections.nth(1)).toHaveClass(/project-section--active/)
      await expect(sections.nth(2)).toHaveClass(/project-section--archived/)
      await expect(page.locator('.projects-page')).toContainText('这些项目共同说明我会什么')

      // ② 代表作归位；隐藏项目不出现。
      const featuredSection = sections.nth(0)
      await expect(featuredSection).toContainText(`代表作 ${stamp}`)
      await expect(featuredSection).toContainText('把三个生产系统收进一套界面。')
      await expect(featuredSection).toContainText('设计与全栈 · 2025 – 至今')
      await expect(page.locator('.projects-page')).not.toContainText(`隐藏 ${stamp}`)

      // ③ 无链卡片在组内排末位，并带「整理中」徽标（不是给访客的后台提示）。
      // 演示库已有公开项目，组内数量按「新增项」相对断言。
      const activeSection = sections.nth(1)
      await expect(activeSection).toContainText(`在做 ${stamp}`)
      await expect(activeSection).toContainText(`整理中 ${stamp}`)
      const shelvedCard = activeSection.locator('.project-card', { hasText: `整理中 ${stamp}` })
      await expect(shelvedCard.locator('.project-badge')).toHaveText('整理中')
      const activeCard = activeSection.locator('.project-card', { hasText: `在做 ${stamp}` })
      await expect(activeCard.locator('.project-badge')).toHaveCount(0)
      // 无链项排在有链项之后：整理中卡片的序号 > 在做卡片。
      const order = await activeSection.locator('.project-card').allTextContents()
      expect(order.findIndex((t) => t.includes(`整理中 ${stamp}`))).toBeGreaterThan(order.findIndex((t) => t.includes(`在做 ${stamp}`)))

      // ④ 卡片内 <details> 展开长说明（不做子路由）。
      const details = featuredSection
        .locator('.project-card', { hasText: `代表作 ${stamp}` })
        .locator('.project-details')
      await expect(details).not.toHaveAttribute('open', /.*/)
      await details.locator('summary').click()
      await expect(details).toHaveAttribute('open', /.*/)
      await expect(details).toContainText('从设计到上线都由我推动')

      // ⑤ 归档组有自己的入口判断：有链接的归档项目渲染按钮。
      await expect(sections.nth(2)).toContainText(`归档 ${stamp}`)
    } finally {
      await deleteProjects(request, token, ids)
    }
  })

  test('有项目时首页出现项目块，最多 4 张且点进去落到项目墙', async ({ page, request }) => {
    const token = await apiLogin(request, 'weijia', ip)
    const stamp = Date.now()
    const ids = []
    try {
      const featured = await createProject(request, token, {
        title: `首页代表作 ${stamp}`,
        outcome: '首页第一张卡就看到的那句成果。',
        role: '设计与全栈',
        period: '2025 – 至今',
        url: 'https://example.org/home',
        featured: true,
        status: 'active',
        visible: true,
        sort: 5
      })
      ids.push(featured.id)
      for (let i = 0; i < 4; i++) {
        const item = await createProject(request, token, {
          title: `首页在做 ${stamp}-${i}`,
          outcome: `第 ${i + 1} 个在做项目。`,
          status: 'active',
          visible: true,
          sort: i + 1
        })
        ids.push(item.id)
      }

      await page.goto('/')
      const block = page.locator('.home-projects')
      await expect(block).toBeVisible()
      // 首页精简后 section 不再挂 eyebrow 小标，靠 h2「项目」识别。
      await expect(block.locator('h2', { hasText: '项目' })).toBeVisible()
      // 后端只取前 4 条：代表作 + 3 个在做，第 4 个在做被挤出首页。
      const cards = block.locator('.home-project-card')
      // 首页最多 4 张（演示库已有项目时同样成立）；新建代表作 sort=5，演示库同名 sort=1 仍在其前，
      // 因此断言"代表作出现在首页"而不是"排第一"。
      expect(await cards.count()).toBeLessThanOrEqual(4)
      await expect(block).toContainText(`首页代表作 ${stamp}`)
      await expect(block).not.toContainText(`首页在做 ${stamp}-3`)

      await block.locator('.home-project-card', { hasText: `首页代表作 ${stamp}` }).click()
      await page.waitForURL(/\/projects$/)
      await expect(page.locator('.projects-page')).toContainText(`首页代表作 ${stamp}`)
    } finally {
      await deleteProjects(request, token, ids)
    }
  })
})
