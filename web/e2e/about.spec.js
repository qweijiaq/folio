import { expect, test } from '@playwright/test'
import { apiLogin, authHeader, loginHeadersWithIP } from './helpers'

// 关于页是「人」的页面而不是产品说明书：首屏是站主，功能目录只留在折叠区里，
// 且只能出现公开条目 —— 后台管理与部署运维不该被访客看到。
test.describe('关于页（个人介绍）', () => {
  test('首屏给出身份、时间线与联系方式，不泄露后台条目', async ({ page, request }) => {
    // 联系方式默认未配置，先写上邮箱与 GitHub 再断言链接存在；结束后清回空，避免污染其它 spec。
    const token = await apiLogin(request, 'weijia', loginHeadersWithIP('10.9.5.2'))
    const current = await (await request.get('/api/admin/settings', { headers: authHeader(token) })).json()
    const base = current.settings || {}
    const saved = await request.put('/api/admin/settings', {
      headers: authHeader(token),
      data: {
        siteName: base.siteName || '知微',
        siteDesc: base.siteDesc || '',
        siteOwner: base.siteOwner || 'weijia',
        ownerEmail: 'owner@example.com',
        ownerGithub: 'https://github.com/qweijiaq',
        ownerSince: 2021
      }
    })
    expect(saved.ok()).toBeTruthy()

    try {
      await page.goto('/about')

      // ① 首屏「人」：头像、姓名、状态行。
      await expect(page.locator('.about-avatar')).toBeVisible()
      await expect(page.locator('.about-person h1')).not.toBeEmpty()
      await expect(page.locator('.about-status')).toContainText('在做的事')
      await expect(page.locator('.about-talk')).toContainText('可以找我聊')

      // ② 三块并排 + ③ 代表作；时间线用后台填写的 2021 起始年。
      await expect(page.locator('.about-orgs .about-org')).toHaveCount(3)
      await expect(page.locator('.about-timeline')).toContainText('2021')
      await expect(page.locator('.about-timeline')).toContainText('至今')
      // 擅长领域每条都带站内可点证据。
      await expect(page.locator('.about-strength-list a').first()).toHaveAttribute('href', /^\/(articles|docs|projects|timeline)/)

      // 联系方式：配置了邮箱与 GitHub 才出现；站内私信常驻。
      const contact = page.locator('.about-contact-list')
      await expect(contact.locator('a[href="mailto:owner@example.com"]')).toHaveCount(1)
      await expect(contact.locator('a[href="https://github.com/qweijiaq"]')).toHaveCount(1)
      await expect(contact.locator('a[href*="/messages?with="]')).toHaveCount(1)

      await expect(page.locator('.about-work').first()).toBeVisible()

      // ④ 功能目录折叠：默认收起，展开后才出现条目。
      const details = page.locator('.about-stack-details')
      await expect(details).not.toHaveAttribute('open', /.*/)
      await expect(details.locator('.about-stack-group').first()).toBeHidden()

      // 后台条目与后台措辞在任何层级都不能出现（含折叠后的 DOM）。
      const text = await page.locator('.about-page').innerText()
      for (const banned of ['管理后台', '存储设置', '后台概览', '七牛']) {
        expect(text).not.toContain(banned)
      }
      expect(await page.locator('.about-page').innerHTML()).not.toContain('storage-settings')

      // ⑤ 页尾 CTA：配置了邮箱时主按钮是写邮件。
      await expect(page.locator('.about-cta-actions a[href="mailto:owner@example.com"]')).toHaveCount(1)
      await expect(page.locator('.about-cta-actions a[href="/projects"]')).toHaveCount(1)
    } finally {
      await request.put('/api/admin/settings', {
        headers: authHeader(token),
        data: {
          siteName: base.siteName || '知微',
          siteDesc: base.siteDesc || '',
          siteOwner: base.siteOwner || 'weijia',
          ownerEmail: '',
          ownerGithub: '',
          ownerSince: 0
        }
      })
    }
  })

  test('没有配置联系方式时回退到站内私信', async ({ page }) => {
    await page.goto('/about')
    // 默认 demo 数据没有邮箱：主 CTA 回落站内私信，不留死按钮。
    await expect(page.locator('.about-cta-actions a').first()).toHaveAttribute('href', /\/messages\?with=/)
    await expect(page.locator('.about-contact-list a[href^="mailto:"]')).toHaveCount(0)
  })

  // AI 回答里的来源链接是 /about#<feature-id>；折叠区默认收起，
  // 命中锚点必须自动展开，否则点进来的人只会看到一行标题。
  test('带功能锚点进入时自动展开折叠区', async ({ page }) => {
    await page.goto('/about#wiki-links')
    const details = page.locator('.about-stack-details')
    await expect(details).toHaveAttribute('open', '')
    await expect(page.locator('#wiki-links')).toBeVisible()
    await expect(page.locator('#wiki-links')).toContainText('双向链接')
  })
})
