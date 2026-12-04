import { reactive } from 'vue'

// 手绘光标：默认关闭的实验性开关。持久化到 localStorage；触屏设备根本不注入。
const KEY = 'folio.sketchCursor'

function readStored() {
  try {
    return typeof localStorage !== 'undefined' && localStorage.getItem(KEY) === '1'
  } catch {
    return false
  }
}

export const sketchCursor = reactive({
  enabled: readStored()
})

const STYLE_ID = 'folio-sketch-cursor'
// 9x9 的铅笔箭头（data URI SVG），热点在左上角。
const ARROW = `url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='20' height='20' viewBox='0 0 20 20'%3E%3Cpath d='M3 2 L3 16 L7 12 L10 18 L12 17 L9 11 L15 11 Z' fill='none' stroke='%232f4f9e' stroke-width='1.4' stroke-linejoin='round'/%3E%3C/svg%3E") 2 2, auto`

function supportsFinePointer() {
  return typeof window !== 'undefined' && window.matchMedia && window.matchMedia('(pointer: fine)').matches
}

function injectStyle() {
  if (typeof document === 'undefined') return
  if (document.getElementById(STYLE_ID)) return
  const style = document.createElement('style')
  style.id = STYLE_ID
  // 输入区仍是 I-beam，交互元素用 pointer：优先保证可用性，手绘光标只替换默认箭头。
  style.textContent = `
    html.sketch-cursor, html.sketch-cursor body { cursor: ${ARROW}; }
    html.sketch-cursor a, html.sketch-cursor button, html.sketch-cursor [role="button"] { cursor: pointer; }
    html.sketch-cursor input, html.sketch-cursor textarea, html.sketch-cursor select { cursor: auto; }
  `
  document.head.appendChild(style)
}

function removeStyle() {
  if (typeof document === 'undefined') return
  document.getElementById(STYLE_ID)?.remove()
}

// 应用当前开关状态：只有「开启 + 精细指针」才注入，否则确保移除。
export function applySketchCursor() {
  if (typeof document === 'undefined') return
  const active = sketchCursor.enabled && supportsFinePointer()
  document.documentElement.classList.toggle('sketch-cursor', active)
  if (active) injectStyle()
  else removeStyle()
}

export function setSketchCursor(enabled) {
  sketchCursor.enabled = Boolean(enabled)
  localStorage.setItem(KEY, sketchCursor.enabled ? '1' : '0')
  applySketchCursor()
}

export function toggleSketchCursor() {
  setSketchCursor(!sketchCursor.enabled)
}

// 纯函数：给定 pointer 类型与开关，判断是否应注入样式（供单测）。
export function shouldInject(enabled, pointerFine) {
  return Boolean(enabled) && Boolean(pointerFine)
}
