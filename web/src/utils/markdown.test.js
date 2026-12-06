import { describe, expect, it } from 'vitest'
import { renderMarkdown } from './markdown'

describe('markdown rendering', () => {
  it('adds heading ids and a table of contents', () => {
    const { html, toc } = renderMarkdown('# 标题\n\n## 小节\n\n正文')
    expect(html).toContain('<h1 id="h-1">标题<a class="heading-anchor"')
    expect(html).toContain('<h2 id="h-2">小节<a class="heading-anchor"')
    expect(toc).toEqual([
      { level: 1, text: '标题', id: 'h-1' },
      { level: 2, text: '小节', id: 'h-2' }
    ])
  })

  it('renders collapsible highlighted code blocks', () => {
    const { html } = renderMarkdown('```js\nconst answer = 42\n```')
    expect(html).toContain('class="code-block"')
    expect(html).toContain('class="code-lang">js')
    expect(html).toContain('class="code-toggle"')
    expect(html).toContain('class="code-copy"')
    expect(html).toContain('hljs')
    expect(html).toContain('answer')
  })

  it('renders run:js fences as runnable sandbox mounts', () => {
    const { html } = renderMarkdown('```run:js\nconsole.log(1)\n```')
    expect(html).toContain('code-runner-mount')
    expect(html).toContain('data-run-lang="js"')
    // 代码经 encodeURIComponent 编码，不直接内联原始尖括号内容
    expect(html).toContain(encodeURIComponent('console.log(1)'))
  })

  it('opens external links safely and lazily loads images', () => {
    const { html } = renderMarkdown('[示例](https://example.com)\n\n![图](image.png)')
    expect(html).toContain('target="_blank"')
    expect(html).toContain('rel="noopener noreferrer"')
    expect(html).toContain('loading="lazy"')
    expect(html).toContain('tabindex="0"')
  })

  it('resolves wiki links and marks missing targets', () => {
    const { html } = renderMarkdown('[[测试文档]] 和 [[不存在]]', {
      '测试文档': { id: 7, kind: 'doc' }
    })
    expect(html).toContain('class="wiki-link" href="/docs/7"')
    expect(html).toContain('测试文档')
    expect(html).toContain('wiki-link--missing')
    expect(html).toContain('[[不存在]]')
  })

  it('escapes raw HTML', () => {
    const { html } = renderMarkdown('<script>alert(1)</script>')
    expect(html).toContain('&lt;script&gt;')
    expect(html).not.toContain('<script>')
  })
})

describe('引用标号 [n]', () => {
  it('把 [1] 渲染成指向证据列表的锚点', () => {
    const { html } = renderMarkdown('先看结论 [1]，再看细节 [2]。')
    expect(html).toContain('<a href="#cite-1" class="cite"')
    expect(html).toContain('<a href="#cite-2" class="cite"')
    expect(html).toContain('>[1]</a>')
  })

  it('普通链接与代码段里的方括号不受影响', () => {
    const { html } = renderMarkdown('见 [1](https://example.com) 和 `arr[1]`')
    // Markdown 链接保持原样，不被引用规则吞掉
    expect(html).toContain('href="https://example.com"')
    expect(html).not.toContain('href="#cite-1"')
    // 行内代码里的 [1] 原样保留
    expect(html).toContain('arr[1]')
  })

  it('引用式链接定义 [1]: url 不被当成引用标号', () => {
    const { html } = renderMarkdown('[1]: https://example.com\n\n正文见 [1]')
    expect(html).not.toContain('href="#cite-1"')
  })

  it('强调、列表、表格里的引用标号同样渲染成锚点', () => {
    const { html } = renderMarkdown('**重点 [1]**\n\n- 条目 [2]\n\n| 列 | 值 |\n| --- | --- |\n| 甲 | [3] |')
    expect(html).toContain('href="#cite-1"')
    expect(html).toContain('href="#cite-2"')
    expect(html).toContain('href="#cite-3"')
  })
})

describe('手绘印章', () => {
  it('已知 stamp 渲染成按钮，不被 wiki 双链吞掉', () => {
    const { html } = renderMarkdown('正文 [[stamp:first-commit]] 结束')
    expect(html).toContain('class="stamp"')
    expect(html).toContain('data-stamp="first-commit"')
    expect(html).not.toContain('wiki-link--missing')
  })

  it('未知 stamp 原样保留文本', () => {
    const { html } = renderMarkdown('看看 [[stamp:not-exist]] 这个')
    expect(html).toContain('[[stamp:not-exist]]')
    expect(html).not.toContain('class="stamp"')
  })
})
