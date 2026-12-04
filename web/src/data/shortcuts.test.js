import { describe, expect, it } from 'vitest'
import { hiddenEntries, modifiers, shortcutList } from './shortcuts.js'

describe('modifiers', () => {
  it('mac 用 ⌘，其它平台用 Ctrl', () => {
    expect(modifiers('MacIntel').mod).toBe('⌘')
    expect(modifiers('iPhone').mod).toBe('⌘')
    expect(modifiers('Win32').mod).toBe('Ctrl')
    expect(modifiers('Linux x86_64').mod).toBe('Ctrl')
  })
})

describe('shortcutList', () => {
  it('包含搜索、本面板、Esc 三类核心快捷键', () => {
    const list = shortcutList('MacIntel')
    const labels = list.map((item) => item.label).join('|')
    expect(labels).toContain('命令面板')
    expect(labels).toContain('快捷键面板')
    expect(labels).toContain('关闭最上层浮层')
  })

  it('⌘K 与平台一致', () => {
    const mac = shortcutList('MacIntel').flatMap((item) => item.keys)
    expect(mac).toContain('⌘ K')
    const win = shortcutList('Win32').flatMap((item) => item.keys)
    expect(win).toContain('Ctrl K')
  })

  it('每条都有非空 keys 与 label', () => {
    for (const item of shortcutList('MacIntel')) {
      expect(item.keys.length).toBeGreaterThan(0)
      expect(item.label).toBeTruthy()
    }
  })
})

describe('hiddenEntries', () => {
  it('访客只看到命令面板入口', () => {
    const items = hiddenEntries()
    expect(items).toHaveLength(1)
    expect(items[0].label).toBe('命令面板')
  })

  it('staff 额外看到构建地图与代码考古', () => {
    const items = hiddenEntries({ staff: true })
    const labels = items.map((item) => item.label)
    expect(labels).toContain('构建地图')
    expect(labels).toContain('代码考古')
  })
})
