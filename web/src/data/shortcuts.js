// 快捷键清单的唯一定义处：面板渲染与测试都读这份常量。
// 每一条都必须是真实存在的行为——面板里不承诺没实现的快捷键。
export function modifiers(platform) {
  // navigator.platform 在浏览器里大多带 'Mac'；测试可显式传入。
  const isMac = /mac|iphone|ipad|ipod/i.test(String(platform || ''))
  return { mod: isMac ? '⌘' : 'Ctrl', alt: isMac ? '⌥' : 'Alt' }
}

export function shortcutList(platform) {
  const { mod } = modifiers(platform)
  return [
    { keys: ['/', `${mod} K`], label: '打开命令面板 / 搜索' },
    { keys: ['?'], label: '打开这个快捷键面板' },
    { keys: ['Esc'], label: '关闭最上层浮层' },
    { keys: ['Tab'], label: '在浮层内循环焦点' }
  ]
}

export function hiddenEntries({ staff = false } = {}) {
  const items = [{ label: '命令面板', hint: '按 / 或 ⌘K', to: 'palette' }]
  if (staff) {
    items.push({ label: '构建地图', hint: '/build-map', to: '/build-map' })
    items.push({ label: '代码考古', hint: '/code-history', to: '/code-history' })
    items.push({ label: '知识图谱', hint: '/graph', to: '/graph' })
  }
  return items
}
