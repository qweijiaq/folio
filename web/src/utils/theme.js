// 主题解析与循环的纯逻辑：ui.js 与 theme-boot.js（首帧脚本）共用同一口径。
// 四个主题 light → dark → terminal → paper → light；存储值非法时回退系统偏好。
export const THEME_KEY = 'folio.theme'
export const THEMES = ['light', 'dark', 'terminal', 'paper']

export const THEME_META = {
  light: { label: '浅色', color: '#f7f6f2' },
  dark: { label: '深色', color: '#121312' },
  terminal: { label: '终端', color: '#0e1116' },
  paper: { label: '纸张', color: '#f5efe4' }
}

export function isTheme(value) {
  return THEMES.includes(value)
}

// stored 是 localStorage 原值；prefersDark 由调用方传入（浏览器环境读 matchMedia）。
export function resolveTheme(stored, prefersDark) {
  if (isTheme(stored)) return stored
  return prefersDark ? 'dark' : 'light'
}

export function nextTheme(theme) {
  const index = THEMES.indexOf(theme)
  return THEMES[(index === -1 ? 0 : index + 1) % THEMES.length]
}

export function themeColor(theme) {
  return (THEME_META[theme] || THEME_META.light).color
}

export function themeLabel(theme) {
  return (THEME_META[theme] || THEME_META.light).label
}
