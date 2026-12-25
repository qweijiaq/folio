import { reactive } from 'vue'
import { prefersReducedMotion } from '../utils/motion'
import { nextTheme as computeNextTheme, resolveTheme, themeColor, themeLabel, THEME_KEY } from '../utils/theme'

const darkMedia = window.matchMedia ? window.matchMedia('(prefers-color-scheme: dark)') : null
const prefersDark = darkMedia && darkMedia.matches

function storedTheme() {
  try { return localStorage.getItem(THEME_KEY) } catch { return null }
}

// 存储值非法时跟随系统；手动切换后写入显式值。
export const ui = reactive({
  theme: resolveTheme(storedTheme(), prefersDark),
  navOpen: false,
  searchOpen: false
})

// applyTheme 将主题应用到文档根节点。
export function applyTheme() {
  document.documentElement.dataset.theme = ui.theme
  const meta = document.querySelector('meta[name="theme-color"]')
  if (meta) meta.setAttribute('content', themeColor(ui.theme))
}

// setTheme 保存并应用指定主题。
export function setTheme(theme) {
  ui.theme = theme
  try { localStorage.setItem(THEME_KEY, theme) } catch { /* 仅当前页面生效 */ }
  applyTheme()
}

// toggleTheme 在可用主题间切换。
let switching = null
export function toggleTheme(event) {
  const origin = event?.currentTarget?.getBoundingClientRect()
  if (!origin || !event.detail || !document.startViewTransition || prefersReducedMotion()) {
    switching?.skipTransition()
    setTheme(computeNextTheme(ui.theme))
    return
  }
  switching?.skipTransition()
  const root = document.documentElement
  const x = Math.round(origin.left + origin.width / 2)
  const y = Math.round(origin.top + origin.height / 2)
  const radius = Math.hypot(Math.max(x, innerWidth - x), Math.max(y, innerHeight - y))
  root.style.setProperty('--theme-origin', `${x}px ${y}px`)
  root.style.setProperty('--theme-radius', `${radius}px`)
  root.classList.add('reveal-theme')
  const transition = document.startViewTransition(() => setTheme(computeNextTheme(ui.theme)))
  switching = transition
  transition.finished.finally(() => {
    if (switching !== transition) return
    switching = null
    root.classList.remove('reveal-theme')
    root.style.removeProperty('--theme-origin')
    root.style.removeProperty('--theme-radius')
  })
}

// currentThemeLabel 返回当前主题的展示名称。
export function currentThemeLabel() {
  return themeLabel(ui.theme)
}

// 跟随系统：localStorage 无显式选择时，系统切换主题实时生效；
// 用户手动 toggle 写入显式值后，监听内不再覆盖（判断依据是 localStorage 有没有 key）。
if (darkMedia && darkMedia.addEventListener) {
  darkMedia.addEventListener('change', (e) => {
    if (storedTheme()) return
    ui.theme = e.matches ? 'dark' : 'light'
    applyTheme()
  })
}
