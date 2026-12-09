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
  test('隐藏项目不出现在项目墙', async ({ page, request }) => {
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

      await page.goto('/projects')
      await expect(page.locator('.projects-page')).not.toContainText(`首页隐藏 ${stamp}`)
    } finally {
      await deleteProjects(request, token, ids)
    }
  })

  test('项目列表按代表作→在做→归档排序，无链项目标"整理中"', async ({ page, request }) => {
    const token = await apiLogin(request, 'weijia', ip)
    const stamp = Date.now()
    const ids = []
    try {
      const featured = await createProject(request, token, {
        title: `代表作 ${stamp}`,
        outcome: '把三个生产系统收进一套界面。',
        url: 'https://example.org/featured',
        repoURL: 'https://github.com/qweijiaq/featured',
        featured: true,
        status: 'active',
        visible: true,
        sort: 3
      })
      ids.push(featured.id)
      const shelved = await createProject(request, token, {
        title: `整理中项目 ${stamp}`,
        summary: '还没有对外入口。',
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
      const rows = page.locator('.project-row')
      await expect(rows.first()).toBeVisible()

      // 单一列表、不分组：代表作排在在做/归档之前，归档垫底，隐藏项不出现。
      // （演示库已有代表作，新代表作不保证第一位。）
      const titles = await rows.locator('h3').allTextContents()
      const idx = (t) => titles.findIndex((x) => x.includes(t))
      const featuredIdx = idx(`代表作 ${stamp}`)
      expect(featuredIdx).toBeGreaterThanOrEqual(0)
      expect(idx(`整理中项目 ${stamp}`)).toBeGreaterThan(featuredIdx)
      expect(idx(`归档 ${stamp}`)).toBeGreaterThan(idx(`整理中项目 ${stamp}`))
      await expect(page.locator('.projects-page')).not.toContainText(`隐藏 ${stamp}`)

      // 导流入口：访问 / 代码链接；无链项目只有「整理中」文字，没有按钮。
      const featuredRow = rows.filter({ hasText: `代表作 ${stamp}` })
      await expect(featuredRow.locator('a[href="https://example.org/featured"]')).toBeVisible()
      await expect(featuredRow.locator('a[href="https://github.com/qweijiaq/featured"]')).toBeVisible()
      const shelvedRow = rows.filter({ hasText: `整理中项目 ${stamp}` })
      await expect(shelvedRow.locator('a')).toHaveCount(0)
      await expect(shelvedRow).toContainText('整理中')
    } finally {
      await deleteProjects(request, token, ids)
    }
  })

})
