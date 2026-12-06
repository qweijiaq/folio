import { describe, expect, it } from 'vitest'
import { extractFrontmatter, guessTitle, parseTags, stripBOM } from './parse'

describe('frontmatter 解析（第 23 条）', () => {
  it('剥掉 UTF-8 BOM，否则 --- 会被当成正文', () => {
    const text = '\uFEFF---\ntitle: 带 BOM\n---\n正文'
    const parsed = extractFrontmatter(text)
    expect(parsed.title).toBe('带 BOM')
    expect(parsed.content.trim()).toBe('正文')
    expect(parsed.content.startsWith('---')).toBe(false)
  })

  it('数组标签 tags: [a, b] 与逗号串 tags: a, b 都拆开并去掉 #', () => {
    expect(extractFrontmatter('---\ntags: [go, #笔记]\n---\nx').tags).toEqual(['go', '笔记'])
    expect(extractFrontmatter('---\ntags: go, 笔记\n---\nx').tags).toEqual(['go', '笔记'])
  })

  it('块状数组标签 tags:\\n  - a\\n  - b', () => {
    const parsed = extractFrontmatter('---\ntitle: 书\ntags:\n  - 小说\n  - 科幻\n---\n正文')
    expect(parsed.tags).toEqual(['小说', '科幻'])
  })

  it('summary / description / abstract 取其一作为摘要', () => {
    expect(extractFrontmatter('---\nsummary: 摘要一\n---\nx').summary).toBe('摘要一')
    expect(extractFrontmatter('---\ndescription: 摘要二\n---\nx').summary).toBe('摘要二')
  })

  it('CRLF 换行同样能解析', () => {
    const parsed = extractFrontmatter('---\r\ntitle: CRLF\r\ntags: [p, q]\r\n---\r\nz')
    expect(parsed.title).toBe('CRLF')
    expect(parsed.tags).toEqual(['p', 'q'])
  })

  it('没有 frontmatter 时保留原文、不误伤', () => {
    const parsed = extractFrontmatter('# 标题\n\n正文')
    expect(parsed.title).toBe('')
    expect(parsed.tags).toEqual([])
    expect(parsed.content).toContain('正文')
  })

  it('标签最多保留 6 个，与 parseTags 上限一致', () => {
    const parsed = extractFrontmatter('---\ntags: [1,2,3,4,5,6,7,8]\n---\nx')
    expect(parsed.tags).toHaveLength(6)
  })
})

describe('既有行为不回归', () => {
  it('stripBOM 只去掉开头一个 BOM', () => {
    expect(stripBOM('\uFEFFabc')).toBe('abc')
    expect(stripBOM('abc')).toBe('abc')
  })

  it('guessTitle 优先 frontmatter，其次一级标题，最后 fallback', () => {
    expect(guessTitle('---\ntitle: FM\n---\n# H', 'f')).toBe('FM')
    expect(guessTitle('# 一级标题\n正文', 'f')).toBe('一级标题')
    expect(guessTitle('正文', 'f')).toBe('f')
  })

  it('parseTags 去重、去 #、限 6 个', () => {
    expect(parseTags('#a, a、b c;d，e；f g')).toEqual(['a', 'b', 'c', 'd', 'e', 'f'])
  })
})
