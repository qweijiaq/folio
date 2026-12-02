import { describe, expect, it, vi } from 'vitest'
import {
  createClickOutsideHandler,
  createFailureGate,
  mergeMessagesById,
  shouldResetThreadOnFailure
} from './messages.js'

describe('mergeMessagesById', () => {
  it('同一 message.id 重复到达（WS 刷新与轮询交叠）只保留一条', () => {
    const existing = [{ id: 2, content: 'a' }, { id: 3, content: 'b' }]
    const incoming = [{ id: 2, content: 'a' }, { id: 4, content: 'c' }, { id: 3, content: 'b' }]
    expect(mergeMessagesById(existing, incoming).map((m) => m.id)).toEqual([2, 3, 4])
  })

  it('加载更早页按 id 升序合并到列表头部', () => {
    const existing = [{ id: 5 }, { id: 6 }]
    const older = [{ id: 3 }, { id: 5 }]
    expect(mergeMessagesById(existing, older).map((m) => m.id)).toEqual([3, 5, 6])
  })

  it('不改动入参数组', () => {
    const existing = [{ id: 1 }]
    const incoming = [{ id: 2 }]
    mergeMessagesById(existing, incoming)
    expect(existing).toHaveLength(1)
    expect(incoming).toHaveLength(1)
  })
})

describe('createClickOutsideHandler', () => {
  const wrap = { id: 'wrap' }
  wrap.closest = (selector) => (selector === '.compose-emoji-wrap' ? wrap : null)
  const outside = { closest: () => null }

  it('面板打开时，点触发按钮/面板内部忽略，点外部收起', () => {
    const close = vi.fn()
    const handler = createClickOutsideHandler({
      selector: '.compose-emoji-wrap',
      isActive: () => true,
      close
    })
    handler({ target: wrap })
    expect(close).not.toHaveBeenCalled()
    handler({ target: outside })
    expect(close).toHaveBeenCalledTimes(1)
  })

  it('面板已收起时任何点击都不触发 close', () => {
    const close = vi.fn()
    const handler = createClickOutsideHandler({
      selector: '.compose-emoji-wrap',
      isActive: () => false,
      close
    })
    handler({ target: outside })
    expect(close).not.toHaveBeenCalled()
  })

  it('无 closest 能力的目标（window 等）按外点处理', () => {
    const close = vi.fn()
    const handler = createClickOutsideHandler({
      selector: '.compose-emoji-wrap',
      isActive: () => true,
      close
    })
    handler({ target: null })
    expect(close).toHaveBeenCalledTimes(1)
  })
})

describe('createFailureGate', () => {
  it('轮询连续失败只放行首次提示，恢复后再次放行', () => {
    const gate = createFailureGate()
    expect(gate.onFailure()).toBe(true)
    expect(gate.onFailure()).toBe(false)
    expect(gate.onFailure()).toBe(false)
    gate.onSuccess()
    expect(gate.onFailure()).toBe(true)
  })
})

describe('shouldResetThreadOnFailure', () => {
  it('轮询（auto=true）失败不清空会话，手动加载失败才清空', () => {
    expect(shouldResetThreadOnFailure(true)).toBe(false)
    expect(shouldResetThreadOnFailure(false)).toBe(true)
    expect(shouldResetThreadOnFailure(undefined)).toBe(true)
  })
})
