import { describe, expect, it } from 'vitest'
import { EASTER_EGGS, matchEgg } from './easterEggs.js'

describe('matchEgg', () => {
  it('命中已知彩蛋词（大小写不敏感、trim）', () => {
    expect(matchEgg('摸鱼')?.label).toBe('摸鱼指南')
    expect(matchEgg('  KONAMI ')?.label).toBe('Konami 秘密')
  })

  it('包含即命中，但普通技术词不误伤', () => {
    expect(matchEgg('摸鱼指南')?.word).toBe('摸鱼')
    expect(matchEgg('前端')).toBeNull()
    expect(matchEgg('缓存')).toBeNull()
    expect(matchEgg('')).toBeNull()
  })

  it('公开彩蛋对访客与 staff 都可见', () => {
    // 剩余彩蛋都是公开项（staff 专属落点已随页面删除），两种身份都能命中。
    expect(matchEgg('摸鱼', { staff: false })?.label).toBe('摸鱼指南')
    expect(matchEgg('摸鱼', { staff: true })?.label).toBe('摸鱼指南')
    expect(matchEgg('konami', { staff: false })?.label).toBe('Konami 秘密')
  })

  it('每个彩蛋都有词/标签/落点', () => {
    for (const egg of EASTER_EGGS) {
      expect(egg.word).toBeTruthy()
      expect(egg.label).toBeTruthy()
      expect(egg.to).toBeTruthy()
    }
  })
})
