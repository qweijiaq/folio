import { describe, expect, it } from 'vitest'
import { applyStamps, STAMPS } from './stamps.js'

describe('applyStamps', () => {
  it('已知 id 渲染成印章按钮', () => {
    const { html, found } = applyStamps('<p>正文 [[stamp:first-commit]] 结束</p>')
    expect(html).toContain('class="stamp"')
    expect(html).toContain('data-stamp="first-commit"')
    expect(html).toContain('第一次提交')
    expect(found).toContain('first-commit')
  })

  it('未知 id 原样保留文本，不吞内容', () => {
    const input = '<p>看看 [[stamp:not-exist]] 这个</p>'
    const { html, found } = applyStamps(input)
    expect(html).toBe(input)
    expect(found).toHaveLength(0)
  })

  it('同一 id 多次出现只记一次 found', () => {
    const { found } = applyStamps('[[stamp:paper-ink]] 和 [[stamp:paper-ink]]')
    expect(found.filter((id) => id === 'paper-ink')).toHaveLength(1)
  })

  it('没有标记时原样返回', () => {
    const input = '<p>什么都没有</p>'
    expect(applyStamps(input).html).toBe(input)
    expect(applyStamps('').html).toBe('')
  })

  it('印章数据都带 label 与 story', () => {
    for (const id of Object.keys(STAMPS)) {
      expect(STAMPS[id].label).toBeTruthy()
      expect(STAMPS[id].story).toBeTruthy()
    }
  })
})
