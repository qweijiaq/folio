// @vitest-environment jsdom
import { expect, test } from 'vitest'
import { renderMarkdown } from './markdown'
import { outlineGroups, readingGuide } from './readingGuide'

const title = '《Learning CSS》全景精读：布局'
const content = '## 开篇导读\n\n**' + title + '**\n\n- 原书：*Learning CSS*\n- 作者：A & B\n- 技术基线：`CSS`\n\n## 1.1 盒模型\n\n段落\n\n^^[批注]'
const doc = { kind: 'article', title, content }

test('精读书名只显示一次，保留原稿、标题锚点、行内格式与批注', () => {
  const guide = readingGuide(doc)
  expect(guide.title + guide.subtitle).toBe(title)
  expect(guide.variant).toBe('')
  expect(guide.source).not.toContain(title)
  expect(doc.content).toBe(content)
  const { html, toc, annotations } = renderMarkdown(guide.source, {}, 'guide', { bibliography: true, articleNotes: true })
  expect(toc).toEqual(renderMarkdown(content).toc)
  expect(annotations).toHaveLength(1)
  const body = document.createElement('div')
  body.innerHTML = html
  expect(body.querySelector('.section-number').textContent).toBe('1.1')
  expect(body.querySelector('.book-facts dd em').textContent).toBe('Learning CSS')
  expect(body.querySelectorAll('.book-facts dd')[1].textContent).toBe('A & B')
  expect(body.querySelector('.book-facts dd code').textContent).toBe('CSS')
})

test('兼容旧文少写的左书名号，副标题有差异时保留两个版本', () => {
  const guide = readingGuide({ ...doc, title: 'Learning CSS》全景精读：现代布局' })
  expect(guide.variant).toBe(title)
  expect(guide.title).toBe('《Learning CSS》')
  expect(guide.subtitle).toBe('全景精读：现代布局')
})

test('普通文章、知识库和书名不同的导读不去重，非标准列表仍按原文显示', () => {
  expect(readingGuide({ ...doc, kind: 'doc' })).toBeNull()
  expect(readingGuide({ ...doc, title: '《Learning Go》全景精读：入门' })).toBeNull()
  expect(readingGuide({ ...doc, content: content.replace('开篇导读', '自序') })).toBeNull()
  const source = readingGuide(doc).source
  for (const markdown of [source.replace('技术基线', '笔记'), source.replace('A & B', 'A\n  - 作者：B')]) {
    expect(renderMarkdown(markdown, {}, 'main', { bibliography: true }).html).toBe(renderMarkdown(markdown).html)
  }
  expect(renderMarkdown(source).html).not.toContain('book-facts')
})

test('目录保留孤立标题及重复小节原有顺序', () => {
  const { toc } = renderMarkdown('### 前记\n\n## 上篇\n\n### 示例\n\n### 示例\n\n## 下篇')
  const groups = outlineGroups(toc)
  expect(groups.map(group => group.children.length)).toEqual([0, 2, 0])
  expect(groups.flatMap(group => [group.heading, ...group.children])).toEqual(toc)
})
