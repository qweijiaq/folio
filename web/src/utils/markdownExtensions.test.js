// @vitest-environment jsdom
import { expect, test } from 'vitest'
import { renderMarkdown } from './markdown'

function render(source) {
  const el = document.createElement('div')
  el.innerHTML = renderMarkdown(source).html
  return el
}

test('命名脚注重复引用可分别返回，兼容数字引用和作者批注', () => {
  const el = render('正文[^ref] 和 [1]，再次引用[^ref]。\n\n^^[作者注]\n\n[^ref]: 资料 **出处**')
  expect(el.querySelector('.footnote-item strong').textContent).toBe('出处')
  expect(el.querySelectorAll('.footnote-item')).toHaveLength(1)
  expect(el.querySelector('.cite')).toBeNull()
  expect(el.textContent).toContain('[1]')
  expect(el.querySelector('[data-annotated]')).toBeTruthy()
  const ids = Array.from(el.querySelectorAll('.footnote-ref a'), a => '#' + a.id)
  expect(Array.from(el.querySelectorAll('.footnote-backref'), a => a.hash)).toEqual(ids)
})

test('语法不影响代码、删除线、公式和普通引用', () => {
  const el = render('`==字== x^2^ H~2~O` 和 ~~删除~~、$x^2 + y^2$\n\n> 普通引用\n\n```md\n- [x] 任务\n> [!NOTE]\n```')
  expect(el.querySelector('mark,sup,sub,.md-task,.md-alert')).toBeNull()
  expect(el.querySelector('s').textContent).toBe('删除')
  expect(el.querySelector('.folio-math').textContent).toBe('x^2 + y^2')
})

test('五种提示块保留段落、嵌套列表和行内格式', () => {
  for (const type of ['NOTE','TIP','IMPORTANT','WARNING','CAUTION']) {
    const el = render('> [!' + type + ']\n> **提示**\n>\n> - 条目')
    const alert = el.querySelector('.md-alert-' + type.toLowerCase())
    expect(alert.querySelector('.md-alert-title svg[aria-hidden="true"] path')).not.toBeNull()
    expect(alert.querySelector('p strong').textContent).toBe('提示')
    expect(el.querySelector('blockquote li').textContent).toBe('条目')
  }
})

test('任务列表不生成原生控件，普通列表与定义列表独立', () => {
  const el = render('- [X] 完成\n  - [ ] 待办\n- 普通\n\n词条\n: 解释')
  expect(el.querySelectorAll('.md-task-box')).toHaveLength(2)
  expect(el.querySelector('input')).toBeNull()
  expect(el.querySelector('dd').textContent).toBe('解释')
})

test('折叠支持内嵌 Markdown、代码中的结束符和标题转义', () => {
  const el = render('<details open>\n<summary><img src=x onerror=alert(1)></summary>\n\n```\n</details>\n```\n\n<details><summary>内层</summary>**答案**</details>\n</details>\n\n结尾')
  expect(el.querySelector('img,details,summary')).toBeNull()
  expect(el.querySelectorAll('.md-fold')).toHaveLength(2)
  expect(el.querySelector('.md-fold-body').hidden).toBe(false)
  expect(el.querySelector('.md-fold-body .md-fold strong').textContent).toBe('答案')
  expect(el.lastElementChild.textContent).toBe('结尾')
})

test('新标题不影响其他章节，重名标题和旧编号可以分别定位', () => {
  const a = renderMarkdown('## 安装 **步骤**\n\n## 安装 步骤')
  const b = renderMarkdown('## 新前言\n\n## 安装 **步骤**\n\n## 安装 步骤')
  expect(b.toc.slice(1)).toEqual(a.toc)
  expect(a.toc.map(h => h.id)).toEqual(['sec-安装-步骤','sec-安装-步骤-2'])
  expect(a.html).toContain('id="h-2"')
})

test('双链按原始标题解析，章节与标题共用锚点，别名按纯文本转义', () => {
  const {html} = renderMarkdown('[[手册#安装 步骤|<b>阅读</b>]] [[手册|常用说明]]', { 手册: {kind:'doc',id:42} })
  expect(html).toContain('href="/docs/42#sec-安装-步骤">&lt;b&gt;阅读&lt;/b&gt;')
  expect(html).toContain('href="/docs/42">常用说明</a>')
})

test('代码文件名与跨行高亮不污染原始文本', () => {
  const code = '/* 开头\n中间\n结尾 */\nconst n = 1\n'
  const el = render('```js title="<test>.js" {2,4-99999999}\n' + code + '```')
  expect(el.querySelector('.code-filename').textContent).toBe('<test>.js')
  expect(el.querySelector('code').textContent).toBe(code)
  expect(el.querySelectorAll('.is-marked')).toHaveLength(2)
  expect(el.querySelector('.is-marked .hljs-comment').textContent).toBe('中间')
})
