import { reactive } from 'vue'
import { nextTheme as computeNextTheme, resolveTheme, themeColor, themeLabel, THEME_KEY } from '../utils/theme'
import { daypartOf, tintOffset as computeTintOffset } from '../utils/daypart'

const darkMedia = window.matchMedia ? window.matchMedia('(prefers-color-scheme: dark)') : null
const prefersDark = darkMedia && darkMedia.matches

const DYNAMIC_COVER_KEY = 'folio.dynamicCover'

// 四态主题（浅 / 深 / 终端 / 纸张）。存储值非法时跟随系统；手动切换后写入显式值。
export const ui = reactive({
  theme: resolveTheme(localStorage.getItem(THEME_KEY), prefersDark),
  navOpen: false,
  searchOpen: false,
  // 动态封面：默认关闭。开启后同一篇在不同时段底色略有不同，文字仍不变。
  dynamicCover: localStorage.getItem(DYNAMIC_COVER_KEY) === '1',
  // 节日装饰：默认关闭。开启后命中节日日期才显示角落装饰。
  festivalDecor: localStorage.getItem('folio.festivalDecor') === '1'
})

export function setFestivalDecor(enabled) {
  ui.festivalDecor = Boolean(enabled)
  localStorage.setItem('folio.festivalDecor', ui.festivalDecor ? '1' : '0')
}

export function setDynamicCover(enabled) {
  ui.dynamicCover = Boolean(enabled)
  localStorage.setItem(DYNAMIC_COVER_KEY, ui.dynamicCover ? '1' : '0')
}

// 当前时刻的封面 tint 偏移：关闭时恒为 0（与既有「同一篇永远同一张封面」一致）。
export function coverTintOffset(date = new Date()) {
  if (!ui.dynamicCover) return 0
  return computeTintOffset(daypartOf(date))
}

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
