import { describe, expect, it } from 'vitest'
import { cacheKey, chunkText, hashText } from './useTranslation.js'

describe('chunkText', () => {
  it('空文本返回空数组', () => {
    expect(chunkText('')).toEqual([])
    expect(chunkText(null)).toEqual([])
  })

  it('短文本原样作为单块', () => {
    const out = chunkText('你好世界')
    expect(out).toEqual([{ text: '你好世界', translatable: true }])
  })

  it('代码块整体保留且不翻译', () => {
    const src = '前言\n\n```js\nconst a = 1\n```\n\n后记'
    const out = chunkText(src)
    const code = out.find((b) => b.text.includes('```'))
    expect(code.translatable).toBe(false)
    expect(code.text).toContain('const a = 1')
  })

  it('超长文本按 limit 切块，每块不超过上限', () => {
    const paragraph = '这是一段很长的正文。'.repeat(400) // ~3600 字
    const out = chunkText(paragraph, 2000)
    expect(out.length).toBeGreaterThan(1)
    for (const block of out) {
      // 单块可翻译文本不超过 limit
      if (block.translatable) expect(block.text.length).toBeLessThanOrEqual(2000)
    }
    // 拼接回去内容不丢
    expect(out.map((b) => b.text).join('')).toBe(paragraph)
  })

  it('优先在段落边界切分', () => {
    const first = 'A'.repeat(1500)
    const second = 'B'.repeat(1000)
    const src = `${first}\n\n${second}`
    const out = chunkText(src, 2000)
    expect(out.length).toBe(2)
    expect(out[0].text).toBe(first)
  })
})

describe('hashText / cacheKey', () => {
  it('相同文本哈希稳定，不同语言 key 不同', () => {
    expect(hashText('abc')).toBe(hashText('abc'))
    expect(hashText('abc')).not.toBe(hashText('abd'))
    expect(cacheKey('abc', 'en')).not.toBe(cacheKey('abc', 'ja'))
    expect(cacheKey('abc', 'en').startsWith('folio.translate.en.')).toBe(true)
  })
})
