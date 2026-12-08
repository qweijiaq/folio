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

  it('批注紧跟在标题后也能配对', () => {
    const r = renderMarkdown('## 小节\n\n^^[这一节的批注]')
    expect(r.annotations).toHaveLength(1)
    expect(r.html).toContain('data-annotated="note-1"')
  })
})
