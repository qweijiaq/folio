import { describe, expect, it } from 'vitest'
import { renderMarkdown } from './markdown'

describe('markdown rendering', () => {
  it('adds heading ids and a table of contents', () => {
    const { html, toc } = renderMarkdown('# 标题\n\n## 小节\n\n正文')
    expect(html).toContain('<h1 id="sec-标题"><span id="h-1"')
    expect(html).toContain('<h2 id="sec-小节"><span id="h-2"')
    expect(toc).toEqual([
      { level: 1, text: '标题', id: 'sec-标题' },
      { level: 2, text: '小节', id: 'sec-小节' }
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

  it('renders legacy run:js fences as static code', () => {
    const { html } = renderMarkdown('```run:js\nconsole.log(1)\n```')
    expect(html).not.toMatch(/code-runner|code-explain|iframe/)
    expect(html).toContain('language-js')
    expect(html.replace(/<[^>]+>/g, '')).toContain('console.log(1)')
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
    expect(html).toContain('>不存在</span>')
    const missing = renderMarkdown('[[原文#片段|显示的名字]]').html
    expect(missing).toContain('>显示的名字</span>')
    expect(missing).not.toContain('>[[原文')
  })

  it('escapes raw HTML', () => {
    const { html } = renderMarkdown('<script>alert(1)</script>')
    expect(html).toContain('&lt;script&gt;')
    expect(html).not.toContain('<script>')
  })
})

describe('引用标号 [n]', () => {
  const renderAnswer = source => renderMarkdown(source, {}, 'answer', { citationCount: 3 })

  it('普通文章或不存在的来源不产生失效链接', () => {
    expect(renderMarkdown('示例 [1] 和数组 arr[2]').html).not.toContain('class="cite"')
    expect(renderAnswer('[0] [4]').html).not.toContain('class="cite"')
  })

  it('把 [1] 渲染成指向证据列表的锚点', () => {
    const { html } = renderAnswer('先看结论 [1]，再看细节 [2]。')
    expect(html).toContain('<a href="#cite-1" class="cite"')
    expect(html).toContain('<a href="#cite-2" class="cite"')
    expect(html).toContain('>[1]</a>')
  })

  it('普通链接与代码段里的方括号不受影响', () => {
    const { html } = renderAnswer('见 [1](https://example.com) 和 `arr[1]`')
    // Markdown 链接保持原样，不被引用规则吞掉
    expect(html).toContain('href="https://example.com"')
    expect(html).not.toContain('href="#cite-1"')
    // 行内代码里的 [1] 原样保留
    expect(html).toContain('arr[1]')
  })

  it('引用式链接定义 [1]: url 不被当成引用标号', () => {
    const { html } = renderAnswer('[1]: https://example.com\n\n正文见 [1]')
    expect(html).not.toContain('href="#cite-1"')
  })

  it('强调、列表、表格里的引用标号同样渲染成锚点', () => {
    const { html } = renderAnswer('**重点 [1]**\n\n- 条目 [2]\n\n| 列 | 值 |\n| --- | --- |\n| 甲 | [3] |')
    expect(html).toContain('href="#cite-1"')
    expect(html).toContain('href="#cite-2"')
    expect(html).toContain('href="#cite-3"')
  })
})

describe('手绘印章', () => {
  it('略过旧版印章但保留代码中的原文', () => {
    const { html } = renderMarkdown('正文 [[stamp:first-commit]] 结束')
    expect(html).not.toContain('stamp')
    expect(renderMarkdown('`[[stamp:first-commit]]`').html).toContain('[[stamp:first-commit]]')
    expect(html).not.toContain('wiki-link--missing')
  })

  it('未知 stamp 原样保留文本', () => {
    const { html } = renderMarkdown('看看 [[stamp:not-exist]] 这个')
    expect(html).toContain('[[stamp:not-exist]]')
    expect(html).not.toContain('class="stamp"')
  })
})
