import { describe, expect, it } from 'vitest'
import { COMMAND_HELP, THEMES, parseCommand, tokenize } from './terminalCommands.js'

describe('tokenize', () => {
  it('按空格切分，双引号内保留空格', () => {
    expect(tokenize('find 缓存')).toEqual(['find', '缓存'])
    expect(tokenize('open "hello world"')).toEqual(['open', 'hello world'])
    expect(tokenize('  theme   dark  ')).toEqual(['theme', 'dark'])
    expect(tokenize('')).toEqual([])
  })
})

describe('parseCommand', () => {
  it('已知命令解析出 name 与 args', () => {
    expect(parseCommand('open 1')).toEqual({ name: 'open', args: ['1'], unknown: false, empty: false })
    expect(parseCommand('THEME terminal')).toEqual({ name: 'theme', args: ['terminal'], unknown: false, empty: false })
  })

  it('未知命令标记 unknown，不抛错', () => {
    const out = parseCommand('rm -rf /')
    expect(out.unknown).toBe(true)
    expect(out.name).toBe('rm')
  })

  it('空输入标记 empty', () => {
    expect(parseCommand('   ').empty).toBe(true)
  })
})

describe('metadata', () => {
  it('help 覆盖全部命令，主题白名单完整', () => {
    const names = COMMAND_HELP.map(([n]) => n.split(' ')[0])
    expect(new Set(names)).toEqual(new Set(['help', 'ls', 'open', 'find', 'cat', 'clear', 'theme', 'whoami']))
    expect(THEMES).toEqual(['light', 'dark', 'terminal', 'paper'])
  })
})
