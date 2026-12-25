import { expect, test } from '@playwright/test'
import { apiLogin, authHeader, login, loginHeadersWithIP } from './helpers'

const steps = '```folio-steps title="顺序"\n索引 | 检索目录\n查找 | 定位内容\n展示 | 显示正文\n```'
const compare = '```folio-compare\n![依次](/examples/serial.svg)\n![同时](/examples/parallel.svg)\n```'

async function openExample(page) {
  await page.route('**/api/docs/2', async route => {
    const response = await route.fetch()
    const json = await response.json()
    json.doc.content = [steps, compare, '一条行内公式 $' + 'a'.repeat(100) + '$。'].join('\n\n')
    await route.fulfill({ response, json })
  })
  await page.goto('/articles/2')
  await expect(page.locator('.reader-figure')).toHaveCount(2)
}

test('一次示范、暂停、重播、接管和拖动互不干扰', async ({page}) => {
  await openExample(page)
  const player = page.locator('.step-frame')
  await player.scrollIntoViewIfNeeded()
  const pause = page.getByRole('button', {name:'暂停演示'})
  await expect(pause).toBeVisible()
  await pause.click()
  await expect(player.getByRole('button', {name:'上一步'})).toBeDisabled()
  await page.getByRole('button', {name:'重播演示'}).click()
  await expect(player.getByRole('button', {name:'查找'})).toHaveAttribute('aria-pressed', 'true')
  await player.getByRole('button', {name:'索引'}).press('Enter')
  const slider = page.getByRole('slider')
  await slider.scrollIntoViewIfNeeded()
  await expect.poll(() => slider.locator('img').evaluateAll(images => images.every(img => img.naturalWidth > 0))).toBe(true)
  const box = await slider.boundingBox()
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2)
  await page.mouse.down()
  await page.mouse.move(box.x + box.width / 4, box.y + box.height / 2, { steps: 4 })
  await page.mouse.up()
  await expect(slider).toHaveAttribute('aria-valuenow','25')
  await slider.press('ArrowRight')
  await expect(slider).toHaveAttribute('aria-valuenow','30')
  await expect(page.locator('.image-lightbox')).toHaveCount(0)
  await page.locator('.theme-toggle').click()
  await expect(page.locator('html')).toHaveAttribute('data-theme','dark')
  await expect(slider).toHaveAttribute('aria-valuenow','30')
  await player.scrollIntoViewIfNeeded()
  await page.waitForTimeout(3350)
  await expect(player.getByRole('button', {name:'索引'})).toHaveAttribute('aria-pressed', 'true')
})

test('窄屏和减弱动态效果下仍可操作、阅读长公式并打开目录', async ({page}) => {
  await page.emulateMedia({ reducedMotion:'reduce' })
  await page.setViewportSize({width:375,height:812})
  await openExample(page)
  await expect(page.getByRole('button', {name:'下一步'})).toBeDisabled()
  await page.getByRole('button', {name:'回到第一步'}).click()
  await expect(page.getByRole('button', {name:'上一步'})).toBeDisabled()
  const slider = page.getByRole('slider')
  await slider.press('End')
  await expect(slider).toBeFocused()
  await expect(slider).toHaveAttribute('aria-valuenow','100')
  await slider.press('Home')
  await expect(slider).toHaveAttribute('aria-valuenow','0')
  await page.locator('.katex').waitFor()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(375)
  await page.goto('/articles/1')
  const trigger = page.getByRole('button',{name:'打开目录'})
  await trigger.click()
  await expect(page.getByRole('dialog',{name:'目录'})).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(trigger).toBeFocused()
})

test('写作器可插入两种图，修改同一位置的说明，保存后重新阅读', async ({page,request}) => {
  const headers = authHeader(await apiLogin(request, 'weijia', loginHeadersWithIP('10.43.21.71')))
  await page.setExtraHTTPHeaders(loginHeadersWithIP('10.43.21.72'))
  await login(page)
  await page.goto('/write')
  await page.locator('#editor-title').fill('阅读演示测试')
  const editor = page.locator('.editor-input')
  const dialog = page.getByRole('dialog',{name:'Markdown 语法帮助'})
  for (const name of ['分步演示','双图对照']) {
    await page.getByRole('button',{name:'语法帮助'}).click()
    await dialog.getByRole('button',{name:'互动插图'}).click()
    if (name === '双图对照') await dialog.getByRole('button',{name:/双图对照/}).click()
    await expect(dialog.locator('.reader-figure')).toBeVisible()
    await dialog.getByRole('button',{name:'插入示例'}).click()
    await expect(editor).toBeFocused()
  }
  await expect(page.locator('.reader-figure')).toHaveCount(2)
  await editor.fill((await editor.inputValue()).replace('查询数据', '查找文章'))
  await expect(page.getByRole('button',{name:'查找文章'})).toBeVisible()
  const posted = page.waitForResponse(r => r.url().endsWith('/api/docs') && r.request().method() === 'POST')
  await page.getByRole('button',{name:'存为草稿'}).click()
  const {doc} = await (await posted).json()
  try {
    await page.waitForURL(/\/admin/)
    await page.goto('/articles/' + doc.id)
    await expect(page.locator('.reader-figure')).toHaveCount(2)
    await expect(page.getByRole('button',{name:'查找文章'})).toBeVisible()
  } finally {
    await request.delete('/api/docs/' + doc.id, {headers})
  }
})

test('合集篇目只在宽屏取数，随文章切换，高亮当前篇', async ({page}) => {
  await page.setViewportSize({width:320, height:720})
  const requests = []
  page.on('request', req => {
    if (req.url().includes('/api/series/')) requests.push(req.url())
  })
  await page.goto('/articles/1')
  await expect(page.locator('#article-toc-slot button')).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(320)
  expect(requests).toHaveLength(0)
  await page.setViewportSize({width:1440, height:900})
  const rail = page.getByRole('navigation', {name:'合集篇目'})
  await expect(rail.locator('[aria-current=page]')).toHaveAttribute('href','/articles/1')
  const next = rail.locator('.series-rail-entry:not([aria-current])').first()
  const href = await next.getAttribute('href')
  await next.click()
  await expect(rail.locator('[aria-current=page]')).toHaveAttribute('href',href)
  await expect(page.locator('#article-toc-slot button')).toBeHidden()
})
