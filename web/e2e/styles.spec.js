import { expect, test } from '@playwright/test'

// 跨页样式归位的冷启动守卫：活文档组件挂在文章详情上，
// 但它的样式一度住在只由资源页懒加载的 ugc.css 里。
// 只要没先访问过那些页，直接打开文章就是裸样式。这里每个用例都在全新的 context 里
// 从一个「从未加载过资源页样式表」的状态直接进文章，断言计算样式不是浏览器默认值。
//
// 探针（probe）：部分组件（活文档）需要交互或文章属性才渲染，光等元素出现
// 会把用例写成「能不能点到」。这里把带类名的裸节点挂到 body 上读计算样式——类名规则
// 没跟着首屏加载，探针就会退回浏览器默认值，正是要抓的回归。

async function firstArticlePath(request) {
  const res = await request.get('/api/docs?kind=article&pageSize=1')
  expect(res.ok()).toBeTruthy()
  const items = (await res.json()).items || []
  expect(items.length, '库里需要至少一篇文章来验证详情页样式').toBeGreaterThan(0)
  return `/articles/${items[0].id}`
}

async function probeStyle(page, className, tagName, props) {
  return page.evaluate(
    ({ className, tagName, props }) => {
      const el = document.createElement(tagName)
      el.className = className
      el.setAttribute('aria-hidden', 'true')
      el.style.position = 'fixed'
      el.style.left = '-9999px'
      document.body.appendChild(el)
      const cs = getComputedStyle(el)
      const out = {}
      // 用属性访问（cs.borderLeftStyle）而不是 getPropertyValue：后者要 kebab-case，
      // 传驼峰会静默返回空串，探针就永远「读不到值」而不是暴露真问题。
      for (const p of props) out[p] = cs[p]
      el.remove()
      return out
    },
    { className, tagName, props }
  )
}

test.describe('冷启动直接进文章详情，四件套样式完整', () => {
  test('活文档面板不是裸样式', async ({ page, request }) => {
    await page.goto(await firstArticlePath(request))

    // 活文档问答：面板左侧粗描边 + 引用条左边框，都是组件样式里的固定值。
    const livedoc = await probeStyle(page, 'livedoc-quote', 'blockquote', ['borderLeftStyle', 'borderLeftWidth', 'paddingLeft'])
    expect(livedoc.borderLeftStyle, 'livedoc 样式没跟着首屏加载').toBe('solid')
    expect(livedoc.borderLeftWidth).toBe('3px')
    expect(livedoc.paddingLeft).toBe('14px')

    const drawer = await probeStyle(page, 'livedoc-panel', 'div', ['borderLeftStyle', 'borderLeftWidth', 'width'])
    expect(drawer.borderLeftStyle).toBe('solid')
    // 线预算改版：面板左边框从 2px 降为 1px 细线，非零即证明样式表已加载。
    expect(drawer.borderLeftWidth).toBe('1px')
  })
})

test.describe('主题安全', () => {
  test('dark 下媒体徽标与底色的对比度达标，不再深字压深底', async ({ page }) => {
    await page.addInitScript(() => window.localStorage.setItem('folio.theme', 'dark'))
    await page.goto('/media/image')

    const badge = await page.evaluate(() => {
      const el = document.createElement('span')
      el.className = 'media-card-badge'
      el.textContent = '动图'
      el.style.position = 'fixed'
      el.style.left = '-9999px'
      document.body.appendChild(el)
      const cs = getComputedStyle(el)
      const root = getComputedStyle(document.documentElement)
      const out = {
        color: cs.color,
        background: cs.backgroundColor,
        surface: root.getPropertyValue('--surface').trim()
      }
      el.remove()
      return out
    })

    // 旧实现是 color: var(--surface) 压固定深底，dark 下两者都是深色（1.01:1）。
    expect(badge.color, '徽标字色仍是 var(--surface)，dark 下与底色同向').not.toBe(badge.surface)

    const ratio = await page.evaluate(({ fg, bg }) => {
      const parse = (v) => v.match(/[\d.]+/g).slice(0, 3).map(Number)
      const luminance = (rgb) => {
        const c = rgb.map((x) => {
          const s = x / 255
          return s <= 0.03928 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4)
        })
        return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2]
      }
      const a = luminance(parse(fg))
      const b = luminance(parse(bg))
      return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05)
    }, { fg: badge.color, bg: badge.background })

    expect(ratio, `dark 下徽标对比度 ${ratio.toFixed(2)}:1 低于 4.5:1`).toBeGreaterThanOrEqual(4.5)
  })

  test('terminal 与 paper 主题的代码块不回落白底', async ({ page, request }) => {
    const path = await firstArticlePath(request)
    for (const theme of ['terminal', 'paper']) {
      await page.addInitScript((t) => window.localStorage.setItem('folio.theme', t), theme)
      await page.goto(path)
      await expect(page.locator('h1').first()).toBeVisible()
      const codeBg = await page.evaluate(() => {
        const el = document.createElement('div')
        el.className = 'code-block'
        el.style.position = 'fixed'
        el.style.left = '-9999px'
        document.body.appendChild(el)
        const bg = getComputedStyle(el).backgroundColor
        el.remove()
        return bg
      })
      expect(codeBg, `${theme} 主题的 --code-bg 落回白底`).not.toBe('rgb(255, 255, 255)')
    }
  })
})
