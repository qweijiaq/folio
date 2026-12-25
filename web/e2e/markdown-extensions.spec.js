import { expect, test } from '@playwright/test'
import { apiLogin, authHeader, login, loginHeadersWithIP } from './helpers'

const content = [
  '一张纸的==面积==是 1 m^2^，造纸需要水 H~2~O。[^iso]',
  '> [!NOTE]\n> A 系列纸张每次沿长边对折，长宽比保持不变。',
  '长宽比\n: 纸张长边与短边的比值。',
  '- [x] 测量纸张\n- [ ] 对折验证',
  '<details>\n<summary>为什么是根号二？</summary>\n\n设长宽比为 $r$，对折后 $r=2/r$，因此 **$r=\\sqrt{2}$**。\n\n</details>',
  '[^iso]: 参见 ISO 216 纸张尺寸标准。'
].join('\n\n')

for (const mobile of [false, true]) {
  test.describe(mobile ? '触屏脚注' : '桌面脚注', () => {
    test.use({ hasTouch: mobile, viewport: { width: mobile ? 375 : 1440, height: 1300 } })
    test('脚注预览、双向跳转和折叠正文', async ({ page, request }) => {
      const headers = authHeader(await apiLogin(request, 'weijia', loginHeadersWithIP('10.42.31.51')))
      const res = await request.post('/api/docs', { headers, data: { kind:'article', title:'纸张上的数学', status:'published', content } })
      expect(res.ok()).toBeTruthy()
      const { doc } = await res.json()
      try {
        await page.goto('/articles/' + doc.id)
        const fold = page.getByRole('button', { name: '为什么是根号二？' })
        await expect(fold).toHaveAttribute('aria-expanded', 'false')
        await fold.press('Enter')
        await expect(page.locator('.md-fold-body .katex').first()).toBeVisible()
        await expect(page.locator('.md-task-box')).toHaveCount(2)
        await expect(page.locator('mark')).toHaveText('面积')
        await expect(page.locator('.md-alert-title')).toHaveText('说明')
        const alert = page.locator('.md-alert-note')
        const label = await alert.locator('.md-alert-title').boundingBox()
        const body = await alert.locator('p').boundingBox()
        if (mobile) {
          expect(body.y).toBeGreaterThan(label.y + label.height)
          expect(body.x).toBeCloseTo(label.x, 0)
        } else {
          expect(body.x).toBeGreaterThan(label.x + label.width)
          expect(body.y).toBeCloseTo(label.y, 0)
        }
        await expect(page.locator('.prose dt')).toHaveText('长宽比')
        if (process.env.FOLIO_PROOF) {
          await page.locator('.md-alert-title').click()
          const box = await page.locator('.prose').first().boundingBox()
          const margin = mobile ? 16 : 32
          await page.screenshot({ path: '/tmp/ext-' + mobile + '.png', clip: {
            x: box.x - margin, y: box.y - margin, width: box.width + 2 * margin, height: box.height + 2 * margin
          } })
        }
        const ref = page.locator('.footnote-ref a')
        await ref.scrollIntoViewIfNeeded()
        if (mobile) await ref.tap()
        else await ref.hover()
        await expect(page.locator('.md-note-preview')).toContainText('ISO 216')
        if (mobile) await page.getByRole('button',{name:/查看脚注/}).tap()
        else await ref.press('Enter')
        await expect(page.locator('.footnote-item')).toBeFocused()
        await page.locator('.footnote-backref').click()
        await expect(ref).toBeFocused()
        await fold.press('Space')
        await expect(page.locator('.md-fold-body')).toBeHidden()
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
      } finally {
        await request.delete('/api/docs/' + doc.id, { headers })
      }
    })
  })
}

test('语法帮助保留光标、插入不重复编号的脚注，支持撤销和焦点返回', async ({page}) => {
  await page.setExtraHTTPHeaders(loginHeadersWithIP('10.42.31.52'))
  await login(page)
  await page.goto('/write')
  const editor = page.locator('.editor-input')
  await editor.fill('正文[^1]\n\n[^1]: 已有脚注')
  await editor.press('Home')
  await page.locator('.theme-toggle').click()
  const help = page.getByRole('button', { name: '语法帮助' })
  await help.click()
  const dialog = page.getByRole('dialog',{name:'Markdown 语法帮助'})
  await dialog.getByRole('button',{name:'结构',exact:true}).click()
  if (process.env.FOLIO_PROOF) await dialog.screenshot({path:'/tmp/ext-help.png'})
  await dialog.getByRole('button',{name:'注释',exact:true}).click()
  await dialog.getByRole('button',{name:'插入示例'}).click()
  await expect(editor).toBeFocused()
  await expect(editor).toHaveValue(/\[\^2\]/)
  await page.getByRole('button',{name:'撤销',exact:true}).click()
  await expect(editor).toHaveValue('正文[^1]\n\n[^1]: 已有脚注')
  await page.setViewportSize({width:375,height:812})
  const more = page.getByRole('group', { name: '正文工具' }).getByRole('button', { name: /^(更多|收起)$/ })
  await expect(more).toHaveAttribute('aria-expanded', 'false')
  await more.press('Enter')
  await expect(more).toHaveText('收起')
  await expect(more).toHaveAttribute('aria-expanded', 'true')
  await help.click()
  await dialog.getByRole('button',{name:'结构',exact:true}).click()
  await dialog.getByRole('button',{name:'折叠内容',exact:true}).click()
  await dialog.getByRole('button',{name:'查看推导过程'}).click()
  await expect(dialog.getByText('合并同类项',{exact:true})).toBeVisible()
  expect(await dialog.evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true)
  if (process.env.FOLIO_PROOF) await dialog.screenshot({path:'/tmp/ext-small.png'})
  await page.keyboard.press('Escape')
  await expect(help).toBeFocused()
})
