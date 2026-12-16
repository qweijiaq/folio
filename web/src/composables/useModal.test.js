import { afterEach, describe, expect, it, vi } from 'vitest'
import { confirmState } from '../stores/confirm'
import {
  FOCUSABLE_SELECTOR,
  createScrollLock,
  getFocusableElements,
  handleEscape,
  handleTabTrap,
  modalStack,
  nextFocusTarget,
  onGlobalKeydown,
  registerModal,
  unregisterModal
} from './useModal.js'

// 说明：项目约束不引入 jsdom / @vue/test-utils，这里只测 useModal 的
// DOM 无关/轻 DOM 纯函数核心（滚动锁栈、焦点圈、Esc 栈顶语义、Tab 陷阱路由）。

function fakeEl(name, props = {}) {
  return { name, focus: vi.fn(), ...props }
}

function fakeContainer(children = [], { contains = true } = {}) {
  return {
    children,
    focus: vi.fn(),
    querySelectorAll: (selector) => (selector === FOCUSABLE_SELECTOR ? children : []),
    contains: () => contains
  }
}

describe('createScrollLock 滚动锁栈', () => {
  it('两层 open 一层 close 仍保持锁定，全关才恢复原值', () => {
    const style = { overflow: '' }
    const lock = createScrollLock()
    lock.lock(style) // RevisionHistory 开
    lock.lock(style) // 其上的图片灯箱开
    lock.unlock(style) // 灯箱关
    expect(style.overflow).toBe('hidden')
    expect(lock.depth).toBe(1)
    lock.unlock(style) // RevisionHistory 关
    expect(style.overflow).toBe('')
    expect(lock.depth).toBe(0)
  })

  it('首层入锁前已有 overflow 值时，全部释放还原该值', () => {
    const style = { overflow: 'scroll' }
    const lock = createScrollLock()
    lock.lock(style)
    lock.lock(style)
    lock.unlock(style)
    lock.unlock(style)
    expect(style.overflow).toBe('scroll')
  })

  it('空栈 unlock 不动样式（幂等回退，防重复卸载）', () => {
    const style = { overflow: 'auto' }
    const lock = createScrollLock()
    lock.unlock(style)
    expect(style.overflow).toBe('auto')
    expect(lock.depth).toBe(0)
  })
})

describe('焦点圈纯函数', () => {
  it('getFocusableElements 用统一选择器查询并返回数组', () => {
    const btn = fakeEl('btn')
    const link = fakeEl('link')
    const spy = vi.fn(() => [btn, link])
    const container = { querySelectorAll: spy }
    expect(getFocusableElements(container)).toEqual([btn, link])
    expect(spy).toHaveBeenCalledWith(FOCUSABLE_SELECTOR)
    expect(getFocusableElements(null)).toEqual([])
    expect(getFocusableElements({})).toEqual([])
  })

  it('Tab 到最后一个元素回卷到第一个', () => {
    const list = [fakeEl('a'), fakeEl('b'), fakeEl('c')]
    const container = fakeEl('panel')
    expect(nextFocusTarget(list, { shiftKey: false, activeElement: list[2], container })).toBe(list[0])
    // 中间元素放行原生 Tab
    expect(nextFocusTarget(list, { shiftKey: false, activeElement: list[1], container })).toBeNull()
  })

  it('Shift+Tab 在第一个元素或容器自身回卷到最后一个', () => {
    const list = [fakeEl('a'), fakeEl('b')]
    const container = fakeEl('panel')
    expect(nextFocusTarget(list, { shiftKey: true, activeElement: list[0], container })).toBe(list[1])
    expect(nextFocusTarget(list, { shiftKey: true, activeElement: container, container })).toBe(list[1])
    expect(nextFocusTarget(list, { shiftKey: true, activeElement: list[1], container })).toBeNull()
  })

  it('选择器覆盖常规可聚焦元素并跳过 disabled 与 tabindex=-1', () => {
    expect(FOCUSABLE_SELECTOR).toContain('button:not([disabled])')
    expect(FOCUSABLE_SELECTOR).toContain('a[href]')
    expect(FOCUSABLE_SELECTOR).toContain('[tabindex]:not([tabindex="-1"])')
  })
})

describe('modalStack Esc 只关最上层（单层栈顶语义）', () => {
  afterEach(() => {
    modalStack.splice(0)
    confirmState.open = false
  })

  it('嵌套两层时 Esc 只触发栈顶的 onClose', () => {
    const outer = { onClose: vi.fn(), containerRef: { value: null } }
    const inner = { onClose: vi.fn(), containerRef: { value: null } }
    registerModal(outer)
    registerModal(inner)
    expect(handleEscape()).toBe(true)
    expect(inner.onClose).toHaveBeenCalledTimes(1)
    expect(outer.onClose).not.toHaveBeenCalled()
    unregisterModal(inner)
    expect(handleEscape()).toBe(true)
    expect(outer.onClose).toHaveBeenCalledTimes(1)
  })

  it('确认层（ConfirmHost）打开时让位，不关任何浮层（handleEscape 兜底语义；真实运行序下 confirmState.open 已被先注册者清掉，让位靠下方 defaultPrevented 用例）', () => {
    const modal = { onClose: vi.fn(), containerRef: { value: null } }
    registerModal(modal)
    confirmState.open = true
    expect(handleEscape()).toBe(false)
    expect(modal.onClose).not.toHaveBeenCalled()
  })

  it('栈为空时不处理，重复注册不双计', () => {
    expect(handleEscape()).toBe(false)
    const entry = { onClose: vi.fn(), containerRef: { value: null } }
    registerModal(entry)
    registerModal(entry)
    expect(modalStack.filter((e) => e === entry)).toHaveLength(1)
    unregisterModal(entry)
    expect(modalStack).not.toContain(entry)
  })

  // 真实运行序：ConfirmHost 先注册 window keydown，Esc 时同步关确认层并
  // preventDefault；useModal 的全局监听后执行，此时 confirmState.open 已回到
  // false，handleEscape 的兜底检查拦不住——让位必须靠 event.defaultPrevented。
  it('先注册监听 preventDefault 后，后注册的 useModal 全局监听必须让位', () => {
    const modal = { onClose: vi.fn(), containerRef: { value: null } }
    registerModal(modal)
    confirmState.open = true
    const event = { key: 'Escape', defaultPrevented: false, preventDefault: vi.fn() }
    // 模拟 ConfirmHost（先注册）的处理：关确认层 + preventDefault
    confirmState.open = false
    event.preventDefault()
    event.defaultPrevented = true
    // 再走 useModal 全局监听（后注册）
    onGlobalKeydown(event)
    expect(modal.onClose).not.toHaveBeenCalled()
  })

  it('未被 preventDefault 的 Esc 仍关栈顶并接管事件', () => {
    const modal = { onClose: vi.fn(), containerRef: { value: null } }
    registerModal(modal)
    const event = { key: 'Escape', defaultPrevented: false, preventDefault: vi.fn() }
    onGlobalKeydown(event)
    expect(modal.onClose).toHaveBeenCalledTimes(1)
    expect(event.preventDefault).toHaveBeenCalledTimes(1)
  })
})

describe('handleTabTrap 按焦点所在层路由', () => {
  afterEach(() => modalStack.splice(0))

  it('焦点在栈顶容器最后一个元素时 Tab 回卷并接管', () => {
    const list = [fakeEl('close'), fakeEl('copy')]
    const top = fakeContainer(list)
    registerModal({ containerRef: { value: top }, onClose: () => {} })
    expect(handleTabTrap({ activeElement: list[1], shiftKey: false })).toBe(true)
    expect(list[0].focus).toHaveBeenCalledTimes(1)
  })

  it('焦点不在任何浮层容器内时放行（返回 false）', () => {
    const top = fakeContainer([fakeEl('x')], { contains: false })
    registerModal({ containerRef: { value: top }, onClose: () => {} })
    expect(handleTabTrap({ activeElement: fakeEl('page'), shiftKey: false })).toBe(false)
  })

  it('容器内无可聚焦元素时焦点死守容器自身，层外元素不接管', () => {
    const panel = fakeContainer([])
    registerModal({ containerRef: { value: panel }, onClose: () => {} })
    expect(handleTabTrap({ activeElement: panel, shiftKey: false })).toBe(true)
    expect(handleTabTrap({ activeElement: fakeEl('stray'), shiftKey: false })).toBe(false)
  })
})
