import { expect, test } from '@playwright/test'
import { apiLogin, authHeader, login, loginHeadersWithIP } from './helpers'

test('固定首页头条后，新置顶文章排在近期文章和文章列表首位', async ({ page, request }) => {
  const ip = loginHeadersWithIP('10.44.32.14')
  const headers = authHeader(await apiLogin(request, 'weijia', ip))
  const settings = await (await request.get('/api/admin/settings', { headers })).json()
  const original = settings.settings.homeLeadID || 0
  const ids = []
  const create = async title => {
    const res = await request.post('/api/docs', {
      headers, data: { title, content: '测试内容', kind: 'article', pinned: true, status: 'published' }
    })
    expect(res.ok()).toBeTruthy()
    const id = (await res.json()).doc.id
    ids.push(id)
    return id
  }
  try {
    const welcome = await create('欢迎来到知微 · 头条测试')
    const newest = await create('新文章 · 置顶测试')
    await page.setExtraHTTPHeaders(ip)
    await login(page)
    await page.goto('/admin?tab=settings')
    const picker = page.getByRole('combobox', { name: '首页头条' })
    await expect(picker).toBeEnabled()
    await picker.press('Enter')
    await expect(picker).toHaveAttribute('aria-expanded', 'true')
    await page.getByRole('option', { name: '欢迎来到知微 · 头条测试' }).click()
    await expect(picker).toContainText('欢迎来到知微')
    const save = page.getByText('保存站点信息', { exact: true })
    let release
    const gate = new Promise(resolve => { release = resolve })
    await page.route('**/api/admin/settings', async route => {
      await gate
      await route.continue()
    }, { times: 1 })
    const saved = page.waitForResponse(r => r.url().endsWith('/admin/settings') && r.request().method() === 'PUT' && r.ok())
    await save.click()
    await expect(picker).toBeDisabled()
    release()
    await saved
    await expect(picker).toBeEnabled()
    await page.locator('.site-header a[href="/"]').first().click()
    const lead = page.locator('.frontpage-lead')
    await expect(lead).toHaveAttribute('href', '/articles/' + welcome)
    await expect(page.locator('.frontpage-rail-item').first()).toHaveAttribute('href', '/articles/' + newest)
    const response = await page.reload()
    expect(await response.text()).toContain('class="frontpage-lead" href="/articles/' + welcome + '"')
    await expect(lead).toHaveAttribute('href', '/articles/' + welcome)
    const data = await (await request.get('/api/docs?kind=article')).json()
    expect(data.items.slice(0, 2).map(d => d.id)).toEqual([newest, welcome])
    await page.goto('/admin?tab=settings')
    await expect(picker).toContainText('欢迎来到知微')
    await picker.click()
    await page.getByRole('option', { name: '自动跟随文章列表' }).click()
    await Promise.all([page.waitForResponse(r => r.request().method() === 'PUT' && r.ok()), save.click()])
    await page.goto('/')
    await expect(lead).toHaveAttribute('href', '/articles/' + newest)
  } finally {
    await request.put('/api/admin/settings', {headers, data: {homeLeadID: original}})
    for (const id of ids) await request.delete('/api/docs/' + id, {headers})
  }
})
