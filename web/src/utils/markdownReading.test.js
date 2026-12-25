// @vitest-environment jsdom
import { expect, test } from 'vitest'
import { renderMarkdown } from './markdown'

function article(markdown) {
  const root = document.createElement('div')
  const { html, annotations } = renderMarkdown(markdown, {}, 'article', { articleNotes: true })
  root.innerHTML = html
  return { root, annotations }
}

test('中文句号、括号和引号贴着下一句时只闭合对应的粗体', () => {
  const { root } = article('1. **按环境隔离。**变量可限定作用范围。\n2. 用**动态客户端注册（DCR）**时创建对象。\n3. **读“示例”**后检查。')
  expect([...root.querySelectorAll('strong')].map(el => el.textContent)).toEqual([
    '按环境隔离。', '动态客户端注册（DCR）', '读“示例”'
  ])
  expect(root.textContent).not.toContain('**')
})

test('保留转义、行内代码、未配对星号和普通西文语法', () => {
  const { root } = article('`**在代码里。**示例` 和 \\*\\*字。\\*\\*后文\n\n**未结束\n\n**Mixed.**word')
  expect(root.querySelector('strong')).toBeNull()
  expect(root.querySelector('code').textContent).toBe('**在代码里。**示例')
  expect(root.textContent).toContain('**字。**后文')
})

test('以已有短标题代替默认提示名，保留语义、列表与紧随的代码', () => {
  const { root } = article('> [!TIP]\n> **补充理解**：先**验证**。\n>\n> - 一项\n\n> [!WARNING]\n> **当心**：\n>\n> ```python\n> x = 1\n> ```\n\n> [!NOTE]\n> 原书说明：另一个例子。')
  expect([...root.querySelectorAll('.md-alert-title')].map(el => el.textContent)).toEqual(['补充理解', '当心', '原书说明'])
  expect(root.querySelector('.md-alert-tip p strong').textContent).toBe('验证')
  expect(root.querySelector('.md-alert-tip li').textContent).toBe('一项')
  expect(root.querySelector('.md-alert-warning p')).toBeNull()
  expect(root.querySelector('.md-alert-warning code').textContent).toBe('x = 1\n')
  expect(root.querySelector('.md-alert-warning').getAttribute('aria-label')).toBe('警告')
})

test('普通句子、没有标题的说明和内联链接保持原样', () => {
  const { root } = article('> [!NOTE]\n> 这句话有冒号：**正文** [资料](https://example.com/)')
  expect(root.querySelector('.md-alert-title').textContent).toBe('说明')
  expect(root.querySelector('p').textContent).toBe('这句话有冒号：正文 资料')
  expect(root.querySelector('a').href).toBe('https://example.com/')
})

test('提示词与图形、终端、代码分开排版，复制内容仍保留换行', () => {
  const { root } = article('```text\nSummarize what you inspected.\n```\n\n```text\napp/\n└── config\n```\n\n```text\n  hello world\n```\n\n```bash\nnpm run dev\n```')
  expect(root.querySelectorAll('[data-prose-example]')).toHaveLength(1)
  expect(root.querySelector('[data-prose-example] code').textContent).toBe('Summarize what you inspected.\n')
  expect(root.querySelectorAll('.code-copy')).toHaveLength(4)
})

test('折叠文件名按 Markdown 显示，保留路径和安全的纯文本', () => {
  const { root } = article('<details><summary>查看 AGENTS\\.md 与 C:\\\\code <img></summary>示例</details>')
  expect(root.querySelector('.md-fold-toggle').textContent).toBe('查看 AGENTS.md 与 C:\\\\code <img>')
  expect(root.querySelector('.md-fold-toggle img')).toBeNull()
})

test('兼容带结束标记的独立旁批，不误删普通段落', () => {
  const { root, annotations } = article('```jsx\n<Product />\n```\n\n^^[实际可以加上 `loading="lazy"`。]^^\n\n句子里的 ^^[保留]^^')
  expect(annotations).toEqual([{ id: 'note-1', text: '实际可以加上 loading="lazy"。' }])
  expect(root.querySelector('.code-block').dataset.annotated).toBe('note-1')
  expect(root.textContent).toContain('句子里的 ^^[保留]^^')
})
