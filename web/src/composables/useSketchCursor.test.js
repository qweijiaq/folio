import { describe, expect, it } from 'vitest'
import { shouldInject } from './useSketchCursor.js'

describe('shouldInject', () => {
  it('只有开启且精细指针才注入', () => {
    expect(shouldInject(true, true)).toBe(true)
    expect(shouldInject(true, false)).toBe(false)
  })

  it('关闭时无论指针类型都不注入', () => {
    expect(shouldInject(false, true)).toBe(false)
    expect(shouldInject(false, false)).toBe(false)
  })

  it('默认关闭（未显式开启即不注入）', () => {
    expect(shouldInject(undefined, true)).toBe(false)
  })
})
