import { expect, test } from '@playwright/test'

// 跨页样式归位的冷启动守卫：终端 / 正文翻译 / 活文档 / 勘误这四组组件挂在 App.vue 与
// 文章详情上，但它们的样式一度住在只由资源页懒加载的 static-pages.css、ugc.css 里。
// 只要没先访问过那些页，直接打开文章就是裸样式。这里每个用例都在全新的 context 里
// 从一个「从未加载过资源页样式表」的状态直接进文章，断言计算样式不是浏览器默认值。
//
// 探针（probe）：部分组件（终端、活文档）需要交互或文章属性才渲染，光等元素出现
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
  test('正文翻译与勘误条不是裸样式', async ({ page, request }) => {
    await page.goto(await firstArticlePath(request))

    // TranslateToggle：语言按钮带虚线框与圆角，字号取 --fs-meta（13px），
    // 不是浏览器给 <button> 的 13.3333px 默认值。
    const lang = page.locator('.translate-lang').first()
    await expect(lang).toBeVisible()
    const langStyle = await lang.evaluate((el) => {
      const cs = getComputedStyle(el)
      return {
        fontSize: cs.fontSize,
        borderStyle: cs.borderTopStyle,
        borderWidth: cs.borderTopWidth,
        borderRadius: cs.borderTopLeftRadius,
        padding: `${cs.paddingTop} ${cs.paddingRight}`
      }
    })
    expect(langStyle.fontSize, '翻译按钮字号落回浏览器默认值，说明 translate 样式没跟着首屏加载').toBe('13px')
    expect(langStyle.borderStyle).toBe('dashed')
    expect(langStyle.borderWidth).not.toBe('0px')
    expect(langStyle.borderRadius).not.toBe('0px')

    const bar = await page.locator('.translate-bar').evaluate((el) => {
      const cs = getComputedStyle(el)
      return { fontSize: cs.fontSize, gap: cs.rowGap, marginBottom: cs.marginBottom }
    })
    expect(bar.fontSize).toBe('13px')
    expect(bar.gap).toBe('8px')
    expect(bar.marginBottom).toBe('14px')

    // ErrataNotice：「报告错误」是虚线描边按钮，默认 <button> 没有边框。
    const report = page.locator('.errata-report')
    await expect(report).toBeVisible()
    const reportStyle = await report.evaluate((el) => {
      const cs = getComputedStyle(el)
      return { borderStyle: cs.borderTopStyle, borderWidth: cs.borderTopWidth, borderRadius: cs.borderTopLeftRadius }
    })
    expect(reportStyle.borderStyle, '勘误按钮没有边框，说明 errata 样式没跟着首屏加载').toBe('dashed')
    expect(reportStyle.borderWidth).not.toBe('0px')
    expect(reportStyle.borderRadius).not.toBe('0px')
  })

  test('终端面板与活文档面板拿到令牌化配色', async ({ page, request }) => {
    await page.goto(await firstArticlePath(request))

    // 终端：Ctrl+` 打开，面板底色取自 --term-bg，字体是等宽栈。
    await page.keyboard.press('Control+Backquote')
    const panel = page.locator('.site-terminal-panel')
    await expect(panel).toBeVisible()
    const terminal = await panel.evaluate((el) => {
      const cs = getComputedStyle(el)
      const root = getComputedStyle(document.documentElement)
      return {
        background: cs.backgroundColor,
        termBg: root.getPropertyValue('--term-bg').trim(),
        fontFamily: cs.fontFamily,
        borderStyle: cs.borderTopStyle
      }
    })
    expect(terminal.termBg, '--term-bg 令牌缺失').not.toBe('')
    expect(terminal.borderStyle).toBe('solid')
    expect(terminal.fontFamily.toLowerCase()).toContain('mono')

    await page.locator('.site-terminal-head button').click()
    await expect(panel).toHaveCount(0)

    // 活文档问答：面板左侧粗描边 + 引用条左边框，都是组件样式里的固定值。
    const livedoc = await probeStyle(page, 'livedoc-quote', 'blockquote', ['borderLeftStyle', 'borderLeftWidth', 'paddingLeft'])
    expect(livedoc.borderLeftStyle, 'livedoc 样式没跟着首屏加载').toBe('solid')
    expect(livedoc.borderLeftWidth).toBe('3px')
    expect(livedoc.paddingLeft).toBe('14px')

    const drawer = await probeStyle(page, 'livedoc-panel', 'div', ['borderLeftStyle', 'borderLeftWidth', 'width'])
    expect(drawer.borderLeftStyle).toBe('solid')
    expect(drawer.borderLeftWidth).toBe('2px')
  })
})
