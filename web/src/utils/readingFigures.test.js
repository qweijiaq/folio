import { describe, expect, it } from 'vitest'
import { renderMarkdown } from './markdown'

describe('interactive reading figures', () => {
  it('keeps untrusted data out of HTML, preserves annotation and heading anchors', () => {
    const result = renderMarkdown('## 请求\n\n```folio-steps title="说明"\n请求 | <img src=x onerror=alert(1)>\n渲染 | A | B\n```\n\n^^[耗时]')
    expect(result.figures).toEqual([{ kind: 'steps', caption: '说明', steps: [
      {label: '请求', detail: '<img src=x onerror=alert(1)>'}, {label: '渲染', detail: 'A | B'}
    ] }])
    expect(result.html).toContain('data-annotated="note-1"')
    expect(result.html).not.toContain('onerror')
    expect(result.toc).toHaveLength(1)
  })

  it('keeps two images in order', () => {
    const result = renderMarkdown('```folio-compare\n![左](/uploads/1.jpg)\n![右](https://example.org/2.png)\n```')
    expect(result.figures[0].images.map(img => img.alt)).toEqual(['左', '右'])
  })

  it.each(['javascript:alert(1)', 'data:image/svg+xml,a', '//other.test/a', '/a"onerror="x', '/\\evil.com/a'])('rejects %s', url => {
    const result = renderMarkdown('```folio-compare\n![左](' + url + ')\n![右](/b)\n```')
    expect(result.figures).toHaveLength(0)
    expect(result.html).toContain('code-block')
  })

  it.each(['a | only', 'a | b\nc |', 'a|b\nc', 'a|b\n'.repeat(6)])('falls back to code for unfinished steps', source => {
    const result = renderMarkdown('```folio-steps\n' + source + '\n```')
    expect(result.figures).toHaveLength(0)
    expect(result.html).toContain('code-block')
  })
})
