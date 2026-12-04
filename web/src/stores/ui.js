import { reactive } from 'vue'
import { nextTheme as computeNextTheme, resolveTheme, themeColor, themeLabel, THEME_KEY } from '../utils/theme'

const darkMedia = window.matchMedia ? window.matchMedia('(prefers-color-scheme: dark)') : null
const prefersDark = darkMedia && darkMedia.matches

// 四态主题（浅 / 深 / 终端 / 纸张）。存储值非法时跟随系统；手动切换后写入显式值。
export const ui = reactive({
  theme: resolveTheme(localStorage.getItem(THEME_KEY), prefersDark),
  navOpen: false,
  searchOpen: false
})

export function applyTheme() {
  document.documentElement.dataset.theme = ui.theme
  const meta = document.querySelector('meta[name="theme-color"]')
  if (meta) meta.setAttribute('content', themeColor(ui.theme))
}

export function setTheme(theme) {
  ui.theme = theme
  localStorage.setItem(THEME_KEY, theme)
  applyTheme()
}

export function toggleTheme() {
  setTheme(computeNextTheme(ui.theme))
}

export function currentThemeLabel() {
  return themeLabel(ui.theme)
}

// 跟随系统：localStorage 无显式选择时，系统切换主题实时生效；
// 用户手动 toggle 写入显式值后，监听内不再覆盖（判断依据是 localStorage 有没有 key）。
if (darkMedia && darkMedia.addEventListener) {
  darkMedia.addEventListener('change', (e) => {
    if (localStorage.getItem(THEME_KEY)) return
    ui.theme = e.matches ? 'dark' : 'light'
    applyTheme()
  })
}
