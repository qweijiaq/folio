// @vitest-environment jsdom
import { expect, test } from 'vitest'
import { renderMarkdown } from './markdown'

test('正文 HTML 保留语义并过滤任意脚本、事件、样式与危险链接', () => {
  const src = [
    '行内 <mark>标记</mark>，CO<sub>2</sub> 和 <kbd>Esc</kbd>。',
    '<table><tr><td colspan="2">表格</td></tr></table>',
    '<div onclick="x()" style="color:red" class="code-copy"><iframe src="/"></iframe><img src="x" onerror="x()"><a href="javascript:x()">链接</a></div>',
    '```html-book\n<p id="app">正文<script>evil()</script></p>\n```'
  ].join('\n\n')
  const { html } = renderMarkdown(src)
  expect(html).toContain('<mark>标记</mark>')
  expect(html).toContain('<sub>2</sub>')
  expect(html).toContain('<td colspan="2">表格</td>')
  expect(html).toContain('<p>正文</p>')
  expect(html).not.toMatch(/<script|onclick|onerror|javascript:|style=|iframe|code-copy|id="app"/)
})

test('公式分隔符与代码示例互不干扰', () => {
  const { html } = renderMarkdown([
    '行内 $a+b$ 和 \\(c+d\\)，价格 $5 和 $10。',
    '$$x^2$$', '\\[y^2\\]', '```math\nx^3\n```', '`$code$`', '```html\n<mark>原文</mark>\n```'
  ].join('\n\n'))
  expect(html.match(/class="folio-math"/g)).toHaveLength(5)
  expect(html).toContain('$5 和 $10')
  expect(html).toContain('<code>$code$</code>')
  expect(html).not.toContain('<mark>原文</mark>')
})

test('粘贴时语言标记里的零宽字符与附加说明不影响图表和公式识别', () => {
  const { html } = renderMarkdown([
    '```mermaid\u200b\nflowchart LR\n A --> B\n```',
    '```Mermaid title="流程" {1}\nflowchart LR\n A --> B\n```',
    '```\u2060LaTeX {1}\nx^2\n```',
    '```mermaid-example\n示例\n```',
    '```run:mermaid\n示例\n```',
    '````markdown\n```mermaid\n示例\n```\n````'
  ].join('\n\n'))
  expect(html.match(/class="folio-diagram"/g)).toHaveLength(2)
  expect(html.match(/class="folio-math"/g)).toHaveLength(1)
  expect(html.match(/class="code-block"/g)).toHaveLength(3)
})
