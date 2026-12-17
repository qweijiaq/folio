import { describe, expect, it } from 'vitest'
import { renderMarkdown } from './markdown'

describe('作者批注语法 ^^[…]', () => {
  it('把段落与其后紧跟的批注配对', () => {
    const src = '第一段正文。\n\n^^[这段在讲一个要点]\n\n第二段。\n\n^^[第二处批注]'
    const r = renderMarkdown(src)
    expect(r.annotations.map(a => a.text)).toEqual(['这段在讲一个要点', '第二处批注'])
    expect(r.html).toContain('data-annotated="note-1"')
    expect(r.html).toContain('data-annotated="note-2"')
    expect(r.html).not.toContain('^^[')
  })

  it('没写 ^^ 的文章不产生批注', () => {
    const r = renderMarkdown('只有正文，没有批注。')
    expect(r.annotations).toEqual([])
  })

  it('批注紧跟在标题后也能配对并保留目录锚点', () => {
    const r = renderMarkdown('## 小节\n\n^^[这一节的批注]')
    expect(r.annotations).toHaveLength(1)
    expect(r.toc).toEqual([{ level: 2, text: '小节', id: 'sec-小节' }])
    expect(r.html).toContain('data-annotated="note-1"')
    expect(r.html).toContain('id="h-1"')
  })

  it('前方存在图片与多段正文时，批注只挂到紧邻的目标段落而非图片', () => {
    const src = [
      '![题图](https://example.com/a.png)',
      '',
      '第一段普通文字。',
      '',
      '第二段目标文字。',
      '',
      '^^[第一处批注]',
      '',
      '![配图](https://example.com/b.png)',
      '',
      '第三段目标文字。',
      '',
      '^^[第二处批注]'
    ].join('\n')
    const r = renderMarkdown(src)
    expect(r.annotations.map(a => a.text)).toEqual(['第一处批注', '第二处批注'])
    expect(r.html).not.toMatch(/<p[^>]*data-annotated[^>]*class="md-image"/)
    expect(r.html).toContain('<p data-annotated="note-1">第二段目标文字。</p>')
    expect(r.html).toContain('<p data-annotated="note-2">第三段目标文字。</p>')
  })
})
