// 主题解析与循环的纯逻辑：ui.js 与 theme-boot.js（首帧脚本）共用同一口径。
// 仅保留黑白双主题 light ↔ dark；历史缓存值 paper/terminal 向下兼容，非法值回退系统偏好。
export const THEME_KEY = 'folio.theme'
export const THEMES = ['light', 'dark']

export const THEME_META = {
  light: { label: '浅色', color: '#ffffff' },
  dark: { label: '深色', color: '#0a0a0a' }
}

// isTheme 判断取值是否为受支持的主题名。
export function isTheme(value) {
  return THEMES.includes(value)
}

// stored 是 localStorage 原值；prefersDark 由调用方传入（浏览器环境读 matchMedia）。
export function resolveTheme(stored, prefersDark) {
  if (stored === 'terminal') return 'dark'
  if (stored === 'paper') return 'light'
  if (isTheme(stored)) return stored
  return prefersDark ? 'dark' : 'light'
}

// nextTheme 返回循环切换后的下一个主题。
export function nextTheme(theme) {
  const index = THEMES.indexOf(theme)
  return THEMES[(index === -1 ? 0 : index + 1) % THEMES.length]
}

// themeColor 返回主题对应的浏览器强调色。
export function themeColor(theme) {
  return (THEME_META[theme] || THEME_META.light).color
}

// themeLabel 返回主题的中文名称。
export function themeLabel(theme) {
  return (THEME_META[theme] || THEME_META.light).label
}
