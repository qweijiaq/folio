import { expect, test } from '@playwright/test'
import { login, loginHeadersWithIP } from './helpers'

for (const [path, width, theme, toggleEarly] of [['/', 375, 'light'], ['/', 390, 'light', true], ['/docs', 1440, 'dark'], ['/admin', 320, 'light']]) {
  test('顶栏接管前后图形与位置一致 ' + path + ' ' + width, async ({ page }) => {
    await page.setViewportSize({ width, height: 850 })
    if (path === '/admin') {
      await page.setExtraHTTPHeaders(loginHeadersWithIP('10.32.43.56'))
      await login(page)
    }
    await page.addInitScript(value => localStorage.setItem('folio.theme', value), theme)
    let release
    const gate = new Promise(resolve => { release = resolve })
    await page.route('**/assets/index-*.js', async route => {
      await gate
      await route.continue()
    })
    await page.goto(path, { waitUntil: 'commit' })
    const button = page.locator('.theme-toggle')
    const mark = page.locator('.brand-mark')
    const snapshot = async () => {
      await mark.evaluate(img => img.decode())
      await page.evaluate(() => document.fonts.ready)
      const icon = button.locator('svg:visible')
      await expect(icon).toBeVisible()
      expect(await icon.evaluate(el => el.getAnimations().map(a => a.animationName))).toEqual([])
      return {
        logo: await mark.boundingBox(),
        toggle: await icon.boundingBox(),
        brandPixels: await mark.screenshot(),
        themePixels: await icon.screenshot()
      }
    }
    await expect(page.locator('[data-boot-theme]')).toBeVisible()
    const before = await snapshot()
    if (toggleEarly) await button.press('Enter')
    release()
    await expect(page.locator('#app[data-v-app] .theme-toggle')).toBeVisible()
    if (path === '/admin') await expect(page.locator('.user-menu')).toBeVisible()
    if (toggleEarly) {
      await expect(button).toBeFocused()
      await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
      await button.press('Enter')
      await button.press('Tab')
      // 手动切换后的背景过渡完成后再做像素比较。
      await page.locator('.site-header').evaluate(el => Promise.all(el.getAnimations({ subtree: true }).map(a => a.finished)))
    }
    await expect(page.locator('html')).toHaveAttribute('data-theme', theme)
    expect(await snapshot()).toEqual(before)
    expect(await mark.getAttribute('src')).toBe(await page.locator('link[rel=icon][sizes=any]').getAttribute('href'))
  })
}

test('标签页和主屏幕图标可解码，兼容旧地址', async ({ page }) => {
  await page.goto('/')
  const sizes = await page.evaluate(() => Promise.all([
    document.querySelector('link[rel=icon][sizes=any]').href,
    document.querySelector('link[rel=icon][href*="ico?"]').href,
    document.querySelector('link[rel=apple-touch-icon]').href,
    '/favicon.svg'
  ].map(async src => {
    const img = new Image()
    img.src = src
    await img.decode()
    return img.naturalWidth
  })))
  expect(sizes).toEqual([expect.any(Number), 48, 180, sizes[0]])
})

test('离线缓存升级移除旧图标并保留已有离线资源', async ({ page }) => {
  await page.goto('/')
  await page.evaluate(async () => {
    const cache = await caches.open('folio-v7-static')
    await cache.put('/favicon.svg', new Response('old'))
    await cache.put('/assets/previous.js', new Response('previous'))
    await navigator.serviceWorker.register('/sw.js')
    await navigator.serviceWorker.ready
  })
  await page.waitForFunction(() => !!navigator.serviceWorker.controller)
  await page.reload()
  await expect(page.locator('#app[data-v-app] .brand-mark')).toBeVisible()
  expect(await page.evaluate(async () => {
    const cache = await caches.open('folio-v7-static')
    const mark = document.querySelector('.brand-mark')
    await mark.decode()
    return [!!await cache.match('/favicon.svg'), !!await cache.match('/assets/previous.js'), mark.currentSrc]
  })).toEqual([false, true, new URL('/folio-mark-v2.svg', page.url()).href])
})

for (const signedIn of [true, false]) {
  test((signedIn ? '已登录' : '访客') + '刷新时等待会话确认再显示账号入口', async ({ page }) => {
    await page.setExtraHTTPHeaders(loginHeadersWithIP('10.32.43.57'))
    if (signedIn) await login(page)
    await page.goto('/')
    await expect(page.locator('#app[data-v-app]')).toBeAttached()
    let release
    const gate = new Promise(resolve => { release = resolve })
    await page.route('**/api/session', async route => {
      await gate
      await route.continue()
    })
    const session = page.waitForRequest('**/api/session')
    await page.reload({ waitUntil: 'commit' })
    await session
    const header = page.locator('.site-header')
    const theme = header.locator('.theme-toggle')
    await expect(theme).toBeVisible()
    const before = await theme.boundingBox()
    try {
      expect(await header.locator('.nav-login, .user-menu').count()).toBe(0)
    } finally {
      release()
    }
    await expect(header.locator(signedIn ? '.avatar-button canvas' : '.nav-login')).toBeVisible()
    await expect(header.locator(signedIn ? '.nav-login' : '.user-menu')).toHaveCount(0)
    expect(await theme.boundingBox()).toEqual(before)
  })
}
