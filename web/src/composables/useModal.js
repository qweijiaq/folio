// 统一浮层挂钩：遮罩弹层（历史版本、目录抽屉、命令面板、图片灯箱）
// 共用的四件事——body 滚动锁、焦点圈定（Tab 陷阱）、Esc 关闭、关闭后回焦。
// 核心逻辑写成 DOM 无关/轻 DOM 的纯函数导出，便于 node 环境 vitest 直测
// （项目约束不引入 jsdom / @vue/test-utils）。
//
// 嵌套语义（版本历史 → 灯箱）：
// - 滚动锁是可叠加计数器：第一层入栈时记住 body 原值，全部关闭才还原；
// - Esc 走模块级 modalStack，只有栈顶实例响应，下层浮层不受误伤；
// - ConfirmHost（集中式确认层，保持原样自管 Esc）先注册全局监听，处理
//   Esc 时同步 preventDefault；本模块的全局监听见到 defaultPrevented 即让位，
//   避免一次 Esc 同时关掉确认层和它下面的浮层（不能只靠 confirmState.open：
//   ConfirmHost 先执行已把 open 置回 false，后执行的监听读不到）。
import { getCurrentInstance, nextTick, onBeforeUnmount, watch } from 'vue'
import { confirmState } from '../stores/confirm'

// ---------- 纯函数核心（可单测） ----------

// 可聚焦元素选择器：仿 ConfirmHost 的双按钮互扣泛化到容器范围，
// 覆盖链接/按钮/表单/显式 tabindex，跳过 disabled 与 tabindex="-1"。
export const FOCUSABLE_SELECTOR = [
  'a[href]',
  'button:not([disabled])',
  'input:not([disabled])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  '[tabindex]:not([tabindex="-1"])'
].join(', ')

// getFocusableElements 收集容器内可接收焦点的元素。
export function getFocusableElements(container) {
  if (!container || typeof container.querySelectorAll !== 'function') return []
  return Array.from(container.querySelectorAll(FOCUSABLE_SELECTOR))
}

// Tab/Shift+Tab 到首尾时回卷到另一端；容器自身（tabindex=-1）视作起点。
// 返回需要聚焦的元素；无需拦截时返回 null。
export function nextFocusTarget(focusables, { shiftKey, activeElement, container }) {
  if (!focusables.length) return null
  const first = focusables[0]
  const last = focusables[focusables.length - 1]
  const atBoundary = shiftKey
    ? activeElement === first || activeElement === container
    : activeElement === last
  if (!atBoundary) return null
  return shiftKey ? last : first
}

// 滚动锁栈：以“活动锁层数 + 首层记录的 previous”实现叠加安全。
// 传入 document.body.style 或任何 { overflow } 形状的对象即可单测。
export function createScrollLock() {
  let count = 0
  let previous = ''
  return {
    // depth 统计当前打开的弹层数量。
    get depth() {
      return count
    },
    // lock 锁定页面滚动并登记弹层。
    lock(style) {
      if (count === 0) previous = style.overflow
      style.overflow = 'hidden'
      count += 1
    },
    // unlock 解除弹层登记并在无弹层时恢复滚动。
    unlock(style) {
      if (count === 0) return
      count -= 1
      if (count === 0) style.overflow = previous
    }
  }
}

const bodyLock = createScrollLock()

// 非浮层的「页面级」占用者也走同一把锁：移动菜单开着时 body 不该跟着滚，
// 但它不是模态（没有 Tab 陷阱、没有 Esc 栈），所以只借锁，不入 modalStack。
// 用同一计数器意味着「菜单开着又弹出命令面板」两层各自加减，互不干扰。
export function lockBodyScroll() {
  if (typeof document === 'undefined') return
  bodyLock.lock(document.body.style)
}

// unlockBodyScroll 恢复页面滚动并清理锁定样式。
export function unlockBodyScroll() {
  if (typeof document === 'undefined') return
  bodyLock.unlock(document.body.style)
}

// 活动浮层栈（打开顺序入栈）。entry: { onClose, containerRef }
export const modalStack = []

// registerModal 将弹层加入打开栈。
export function registerModal(entry) {
  if (!modalStack.includes(entry)) modalStack.push(entry)
}

// unregisterModal 从打开栈移除弹层。
export function unregisterModal(entry) {
  const index = modalStack.indexOf(entry)
  if (index !== -1) modalStack.splice(index, 1)
}

// Esc 只关闭栈顶浮层；确认层（ConfirmHost）自管 Esc。运行时让位靠全局
// 监听里的 event.defaultPrevented 判定（见 onGlobalKeydown），此处的
// confirmState.open 检查是监听注册顺序被颠倒时的兜底。
// 返回是否已处理，供调用方决定 preventDefault。
export function handleEscape() {
  if (confirmState.open) return false
  const top = modalStack[modalStack.length - 1]
  if (!top) return false
  top.onClose?.()
  return true
}

// Tab 陷阱：从栈顶往下找焦点所在的浮层容器，首尾互扣。
// 返回 true 表示已接管（拦截原生 Tab），仅在需要回卷或死守容器时接管。
export function handleTabTrap({ activeElement, shiftKey }) {
  for (let i = modalStack.length - 1; i >= 0; i--) {
    const container = modalStack[i].containerRef?.value
    if (!container) continue
    const inside = activeElement === container || container.contains?.(activeElement)
    if (!inside) continue
    const focusables = getFocusableElements(container)
    if (!focusables.length) {
      // 容器内无可聚焦元素：焦点死守容器自身（tabindex="-1"），不外逸
      return activeElement === container
    }
    const target = nextFocusTarget(focusables, { shiftKey, activeElement, container })
    // 焦点在本层但不在首尾边界：放行原生 Tab，不拦截
    if (!target) return false
    target.focus?.()
    return true
  }
  return false
}

// 全局按键处理器：先注册者（如 ConfirmHost）已 preventDefault 的按键直接让位，
// 单独导出便于在 node 环境用假事件验证“注册顺序 + 默认阻止”语义。
export function onGlobalKeydown(event) {
  if (event.defaultPrevented) return
  if (event.key === 'Escape') {
    if (handleEscape()) event.preventDefault()
  } else if (event.key === 'Tab') {
    if (handleTabTrap({ activeElement: document.activeElement, shiftKey: event.shiftKey })) {
      event.preventDefault()
    }
  }
}

// 全局按键只挂一次；node 测试环境下无 window，自然跳过。
let keydownInstalled = false
// installGlobalKeydown 安装全局 Esc 与焦点管理监听。
export function installGlobalKeydown() {
  if (keydownInstalled || typeof window === 'undefined') return
  keydownInstalled = true
  window.addEventListener('keydown', onGlobalKeydown)
}

// ---------- composable 门面 ----------

/**
 * @param isOpenRef 控制开合的 ref 或 getter（真值即开；挂载即开传 ref(true)）
 * @param options.containerRef 浮层容器（对话框面板）元素的 ref，容器应带 tabindex="-1" 兜底
 * @param options.onClose      关闭回调（栈顶 Esc 时触发）
 * @param options.lockScroll   是否参与 body 滚动锁，默认 true
 * @param options.focusOnOpen  打开时聚焦：true 首个可聚焦元素（无则容器），函数则代为执行
 */
export function useModal(isOpenRef, options = {}) {
  const { containerRef, onClose, lockScroll = true, focusOnOpen = true } = options
  const entry = { onClose, containerRef }
  let restoreTarget = null
  let active = false

  // activate 激活弹层并将其置顶。
  function activate() {
    if (active) return
    active = true
    installGlobalKeydown()
    registerModal(entry)
    restoreTarget = typeof document !== 'undefined' ? document.activeElement : null
    if (lockScroll && typeof document !== 'undefined') bodyLock.lock(document.body.style)
    if (focusOnOpen) {
      nextTick(() => {
        if (!active) return
        const container = containerRef?.value
        if (!container) return
        if (typeof focusOnOpen === 'function') {
          focusOnOpen(container)
          return
        }
        const first = getFocusableElements(container)[0]
        ;(first || container).focus?.({ preventScroll: true })
      })
    }
  }

  // deactivate 停用弹层并恢复下层焦点。
  function deactivate() {
    if (!active) return
    active = false
    unregisterModal(entry)
    if (lockScroll && typeof document !== 'undefined') bodyLock.unlock(document.body.style)
    // 焦点还给触发元素（仍在文档内且非 body 才还，路由已跳走时打空没意义）
    if (
      restoreTarget &&
      typeof document !== 'undefined' &&
      restoreTarget !== document.body &&
      document.contains?.(restoreTarget)
    ) {
      restoreTarget.focus?.({ preventScroll: true })
    }
    restoreTarget = null
  }

  const readOpen =
    typeof isOpenRef === 'function' ? isOpenRef : () => (isOpenRef ? isOpenRef.value : false)
  watch(() => Boolean(readOpen()), (open) => (open ? activate() : deactivate()), {
    immediate: true
  })

  // 挂载即开的浮层（RevisionHistory）由父级 v-if 直接销毁，
  // 没有 false 沿可依赖，卸载钩子保证锁栈/模态栈回退。
  if (getCurrentInstance()) onBeforeUnmount(deactivate)

  return { entry }
}
