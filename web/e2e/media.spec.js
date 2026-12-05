import { expect, test } from '@playwright/test'
import { apiLogin, authHeader, loginHeadersWithIP } from './helpers'

// T4 媒体写入链路：后台上传 → 列表可见 → 前台 /media 出现 → 下载计数 +1。
// 登录走 apiLogin + folio_token Cookie（同 nav.spec）：避免撞 /auth/login 的 IP 限流桶。
test.use({ extraHTTPHeaders: { 'X-Forwarded-For': '10.21.4.4' } })

// 1×1 的合法 PNG：http.DetectContentType 会判成 image/png，足够过 MIME 白名单。
const pngBuffer = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==',
  'base64'
)

async function loginAs(page, request) {
  const token = await apiLogin(request, 'weijia', loginHeadersWithIP('10.21.4.4'))
  await page.context().addCookies([{ name: 'folio_token', value: token, url: 'http://127.0.0.1:8091' }])
  return token
}

test('admin uploads a media file and it shows up in the frontend gallery', async ({ page, request }) => {
  test.setTimeout(60_000)
  const token = await loginAs(page, request)
  const title = `冒烟上传 ${Date.now()}`

  await page.goto('/admin?tab=media')
  await expect(page.getByRole('heading', { name: '媒体管理', exact: true })).toBeVisible()
  await expect(page.locator('.page-loading')).toHaveCount(0)

  // 面板上传：类型默认 image，填标题后选文件提交。
  await page.fill('#media-title', title)
  await page.locator('.settings-form input[type="file"]').setInputFiles({
    name: 'e2e.png',
    mimeType: 'image/png',
    buffer: pngBuffer
  })
  await expect(page.getByText('e2e.png')).toBeVisible()
  await page.getByRole('button', { name: '上传到资源库' }).click()
  await expect(page.getByText(title, { exact: true }).first()).toBeVisible()

  try {
    // 前台分类页：新上传的资源出现在图片作品集里。
    await page.goto('/media/image')
    const card = page.locator('.media-card', { hasText: title })
    await expect(card).toBeVisible()

    // 灯箱里点「下载原文件」：先 POST 计数再新窗口打开文件。
    await card.click()
    await expect(page.locator('.media-lightbox')).toBeVisible()
    const popup = page.context().waitForEvent('page')
    await page.getByRole('button', { name: /下载原文件/ }).click()
    const opened = await popup
    await opened.close()

    // 计数确实落到后端（列表接口能看到 downloadCount 变成 1）。
    await expect
      .poll(
        async () => {
          const res = await request.get('/api/media?type=image&pageSize=50', { headers: authHeader(token) })
          const items = (await res.json()).items || []
          return items.find((item) => item.title === title)?.downloadCount
        },
        { timeout: 10_000 }
      )
      .toBe(1)
  } finally {
    // 清理：删掉这次上传的记录与对象，避免污染后续用例。
    const res = await request.get('/api/media?type=image&pageSize=50', { headers: authHeader(token) })
    const items = (await res.json()).items || []
    for (const item of items.filter((i) => i.title === title)) {
      await request.delete(`/api/media/${item.id}`, { headers: authHeader(token) })
    }
  }
})

test('the frontend media page shows a visitor-friendly empty state, not an upload prompt', async ({ page }) => {
  await page.goto('/media/video')
  // 空态文案不该再提「上传第一批文件」——访客没有权限上传。
  await expect(page.getByText('上传第一批文件后，它们会出现在这里。')).toHaveCount(0)
  await expect(page.locator('.page-hero h1')).toHaveText('视频')
})
