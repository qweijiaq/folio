import { expect, test } from '@playwright/test'
import { login } from './helpers'

test.use({ extraHTTPHeaders: { 'X-Forwarded-For': '10.44.37.12' } })

// 控制实际响应抵达的时间，确保慢网帧和快速改选都能重复验证。
async function hold(page, pattern) {
  let release
  const gate = new Promise(resolve => { release = resolve })
  let notify
  const started = new Promise(resolve => { notify = resolve })
  await page.route(pattern, async route => {
    notify()
    await gate
    await route.continue()
  }, { times: 1 })
  return { release, started }
}

test('文章与知识库之间没有列表骨架过渡帧，后退不重复请求', async ({ page }) => {
  await page.goto('/articles')
  await expect(page.locator('.doc-card-title').first()).toBeVisible()
  const gate = await hold(page, '**/api/doc-tree')
  const hits = []
  page.on('request', request => {
    const path = new URL(request.url()).pathname
    if (/^\/api\/docs(?:\/\d+)?$/.test(path)) hits.push(path)
  })
  await page.evaluate(() => {
    window.blanks = 0
    function inspect() {
      if (!document.querySelector('.list-page .doc-card-title, .docs-article h1') || document.querySelector('.doc-card--skeleton, .article-skeleton')) window.blanks++
      window.raf = requestAnimationFrame(inspect)
    }
    inspect()
  })
  await page.locator('.primary-nav a[href="/docs"]').click()
  await gate.started
  await expect(page.locator('.list-page .doc-card-title').first()).toBeVisible()
  gate.release()
  await expect(page.locator('.docs-page .tree-link').first()).toBeVisible()
  await page.goBack()
  await expect(page.locator('.list-page .doc-card-title').first()).toBeVisible()
  expect(await page.evaluate(() => { cancelAnimationFrame(window.raf); return window.blanks })).toBe(0)
  expect(hits).toEqual([expect.stringMatching(/^\/api\/docs\/\d+$/), '/api/docs'])
})

test('长文切换复用目录并保持吸顶位置，慢响应不会覆盖最后一次点击', async ({ page }) => {
  await page.goto('/docs')
  await expect(page.locator('.docs-article h1')).toBeVisible()
  const links = page.locator('.doc-tree-row:not(.active) .tree-link')
  const first = await links.nth(0).getAttribute('href')
  const second = await links.nth(1).getAttribute('href')
  const gate = await hold(page, '**/api' + first)
  await page.evaluate(() => window.scrollTo(0, 260))
  const before = await page.evaluate(() => {
    window.side = document.querySelector('.docs-side')
    window.broken = false
    function inspect() {
      if (!window.side.isConnected || !document.querySelector('.docs-article h1') || document.querySelector('.article-skeleton')) window.broken = true
      window.raf = requestAnimationFrame(inspect)
    }
    inspect()
    return window.side.getBoundingClientRect().top
  })
  await links.nth(0).click()
  await gate.started
  await expect(page.locator('.docs-article h1')).toBeVisible()
  await page.locator('.tree-link[href="' + second + '"]').click()
  await expect(page).toHaveURL(new RegExp(second + '$'))
  gate.release()
  await expect(page.locator('.doc-tree-row.active .tree-link')).toHaveAttribute('href', second)
  await expect(page.locator('.docs-article h1')).toHaveText(await page.locator('.doc-tree-row.active .tree-link span').innerText())
  await expect(page.locator('.docs-article h1')).toBeInViewport()
  await expect.poll(() => page.locator('.docs-side').evaluate(el => el.getBoundingClientRect().top)).toBeCloseTo(before, 0)
  expect(await page.evaluate(() => { cancelAnimationFrame(window.raf); return window.broken })).toBe(false)
})

test('后台切换和中途改选保留旧面板，避免面板高度先坍缩再恢复', async ({ page }) => {
  await login(page)
  await page.goto('/admin')
  const old = page.locator('.me-main .content-row-title').first()
  await expect(old).toBeVisible()
  const gate = await hold(page, '**/api/images?*')
  const nav = page.locator('.me-nav')
  const before = await page.locator('.me-main').evaluate(el => el.offsetHeight)
  await nav.getByText('文件管理').click()
  await gate.started
  await expect(old).toBeVisible()
  expect(await page.locator('.me-main').evaluate(el => el.offsetHeight)).toBe(before)
  await nav.getByText('用户管理').click()
  await expect(page.getByRole('heading', { name: '用户列表' })).toBeVisible()
  gate.release()
  await expect(page.locator('.me-main .panel')).toHaveCount(1)
  await expect(page.locator('.me-main .panel h2').first()).toHaveText('用户列表')
})

test('文档请求失败可原位重试，不留下错误正文', async ({ page }) => {
  await page.goto('/docs')
  const first = page.locator('.doc-tree-row:not(.active) .tree-link').first()
  const path = await first.getAttribute('href')
  await page.route('**/api' + path, route => route.fulfill({ status: 500, json: { error: '读取失败' } }), { times: 1 })
  await first.click()
  await page.getByRole('button', { name: '重新加载文档' }).click()
  await expect(page.locator('.docs-article h1')).toBeVisible()
})

test('手机切文档时目录保持到正文就绪，切换后合上', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 })
  const { items } = await (await page.request.get('/api/docs?kind=doc&pageSize=1')).json()
  await page.goto('/docs/' + items[0].id)
  await page.locator('.docs-side-toggle').click()
  const other = page.locator('.doc-tree-row:not(.active) .tree-link').first()
  const path = await other.getAttribute('href')
  const gate = await hold(page, '**/api' + path)
  await other.click()
  await gate.started
  await expect(page.locator('.docs-side')).toBeVisible()
  await expect(page.locator('.docs-article h1')).toBeVisible()
  gate.release()
  await expect(page).toHaveURL(new RegExp(path + '$'))
  await expect(page.locator('.docs-side')).toBeHidden()
  await expect(page.locator('.docs-article h1')).toBeInViewport()
})
