import { test, expect } from '@playwright/test'

async function article(page) {
  await page.setViewportSize({ width: 1440, height: 800 })
  await page.route('**/api/docs/2', async route => {
    const response = await route.fetch()
    const json = await response.json()
    json.doc.content = [
      '开篇。', '^^[第一条旁批]',
      ...Array(20).fill('这是一段引文。'),
      '段落会随字号和行宽重新排版。'.repeat(10), '^^[第二条旁批]',
      ...Array(15).fill('后续段落。')
    ].join('\n\n')
    await route.fulfill({response, json})
  })
  await page.goto('/articles/2')
  await expect(page.locator('.annotation')).toHaveCount(2)
}

test('滚到段落才画括号和显出旁批，重排、回滚或切换主题不会再播放', async ({page}) => {
  await article(page)
  const note = page.locator('[data-note-id="note-2"]')
  const paragraph = page.locator('[data-annotated="note-2"]')
  await expect(page.locator('.annotation').first()).toHaveAttribute('data-phase','shown')
  await expect(note).toHaveAttribute('data-phase','waiting')
  await expect(note).toHaveCSS('opacity','0')
  await page.evaluate(() => {
    window.noteAnimations = []
    document.addEventListener('animationstart', e => {
      if (e.target.closest('[data-note-id="note-2"]')) window.noteAnimations.push(e.animationName)
    })
  })
  await paragraph.evaluate(el => el.scrollIntoView({block:'center',behavior:'instant'}))
  await expect(note).toHaveAttribute('data-phase', 'drawing')
  await expect(note.locator('.annotation-text')).toHaveCSS('opacity','0')
  await expect(note).toHaveAttribute('data-phase', 'shown')
  await expect(note.locator('.annotation-text')).toHaveCSS('opacity','1')
  await page.getByRole('button',{name:'增大字号'}).click()
  await expect.poll(async () => {
    const text = await paragraph.boundingBox()
    const brace = await note.locator('svg').boundingBox()
    return Math.abs(text.y - brace.y) + Math.abs(text.height - brace.height)
  }).toBeLessThan(1)
  await page.locator('.theme-toggle').click()
  await expect(page.locator('html')).toHaveAttribute('data-theme','dark')
  await page.evaluate(() => window.scrollTo({top:0,behavior:'instant'}))
  await page.setViewportSize({width:390,height:800})
  await expect(page.locator('.annotation-ref').first()).toBeVisible()
  await page.setViewportSize({width:1440,height:800})
  await paragraph.evaluate(el => el.scrollIntoView({block:'center',behavior:'instant'}))
  await expect(note).toHaveAttribute('data-phase','shown')
  expect(await page.evaluate(() => window.noteAnimations)).toEqual(['note-brace','note-reveal'])
})

test('减弱动态效果时正文旁批直接可读',async ({page}) => {
  await page.emulateMedia({reducedMotion:'reduce'})
  await article(page)
  await expect(page.locator('.annotation').last()).toHaveAttribute('data-phase', 'shown')
  expect(await page.locator('.article-annotations').evaluate(el => el.getAnimations({subtree:true}).length)).toBe(0)
})
