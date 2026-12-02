import { reactive } from 'vue'

const THEME_KEY = 'folio.theme'

const darkMedia = window.matchMedia ? window.matchMedia('(prefers-color-scheme: dark)') : null
const prefersDark = darkMedia && darkMedia.matches

export const ui = reactive({
  theme: localStorage.getItem(THEME_KEY) || (prefersDark ? 'dark' : 'light'),
  navOpen: false,
  searchOpen: false
})

export function applyTheme() {
  document.documentElement.dataset.theme = ui.theme
  const meta = document.querySelector('meta[name="theme-color"]')
  if (meta) meta.setAttribute('content', ui.theme === 'dark' ? '#1b1917' : '#f6f2ea')
}

export function toggleTheme() {
  ui.theme = ui.theme === 'light' ? 'dark' : 'light'
  localStorage.setItem(THEME_KEY, ui.theme)
  applyTheme()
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
