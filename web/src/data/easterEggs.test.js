import { describe, expect, it } from 'vitest'
import { EASTER_EGGS, matchEgg } from './easterEggs.js'

describe('matchEgg', () => {
  it('命中已知彩蛋词（大小写不敏感、trim）', () => {
    expect(matchEgg('摸鱼')?.label).toBe('摸鱼指南')
    expect(matchEgg('  KONAMI ')?.label).toBe('Konami 秘密')
    expect(matchEgg('folio', { staff: true })?.word).toBe('folio')
  })

  it('包含即命中，但普通技术词不误伤', () => {
    expect(matchEgg('手绘风格', { staff: true })?.word).toBe('手绘')
    expect(matchEgg('前端')).toBeNull()
    expect(matchEgg('缓存')).toBeNull()
    expect(matchEgg('')).toBeNull()
  })

  it('staff 项对访客过滤', () => {
    // folio 是 staff 项：访客查不到，staff 能查到
    expect(matchEgg('folio', { staff: false })).toBeNull()
    expect(matchEgg('folio', { staff: true })?.word).toBe('folio')
    // 摸鱼是公开项，两种身份都能命中
    expect(matchEgg('摸鱼', { staff: false })?.label).toBe('摸鱼指南')
  })

  it('每个彩蛋都有词/标签/落点', () => {
    for (const egg of EASTER_EGGS) {
      expect(egg.word).toBeTruthy()
      expect(egg.label).toBeTruthy()
      expect(egg.to).toBeTruthy()
    }
  })
})
