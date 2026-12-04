import { describe, expect, it } from 'vitest'
import { buildMarkdown, sanitizeFilename } from './useArticleExport.js'

describe('sanitizeFilename', () => {
  it('替换非法字符并去首尾点空格', () => {
    expect(sanitizeFilename('a/b:c*d?"e|f')).toBe('a-b-c-d--e-f')
    expect(sanitizeFilename('  .标题. ')).toBe('标题')
  })

  it('空标题回退 untitled', () => {
    expect(sanitizeFilename('')).toBe('untitled')
    expect(sanitizeFilename('   ')).toBe('untitled')
    expect(sanitizeFilename(null)).toBe('untitled')
  })

  it('按 rune 截断到 60 字', () => {
    const long = '字'.repeat(80)
    expect(Array.from(sanitizeFilename(long)).length).toBe(60)
  })
})

describe('buildMarkdown', () => {
  it('带 frontmatter 与一级标题', () => {
    const md = buildMarkdown({ title: '标题"引号', kind: 'article', content: '正文' })
    expect(md).toContain('---')
    expect(md).toContain('# 标题"引号')
    expect(md).toContain('正文')
    expect(md).toContain('\\"引号')
  })

  it('空内容不崩', () => {
    expect(() => buildMarkdown({})).not.toThrow()
  })
})
