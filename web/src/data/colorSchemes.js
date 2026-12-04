// 配色方案 / 设计 Token 展示数据。这些是「展示用」数据，不直接改站点实际主题变量，
// 只用于访客参考与复制。色块点击复制 HEX；“复制全部 Token”导出 CSS 变量文本。
export const colorSchemes = [
  {
    name: '纸墨（默认）',
    description: '冷白纸面 + 墨色铅笔线 + 单一墨蓝强调色，站点默认主题。',
    colors: [
      { name: '纸面', value: '#f4f3ee' },
      { name: '卡片', value: '#fbfaf5' },
      { name: '墨色', value: '#1e1e1a' },
      { name: '墨蓝', value: '#2f4f9e' },
      { name: '线条', value: '#d7d4c9' }
    ],
    tokens: {
      '--paper': '#f4f3ee',
      '--surface': '#fbfaf5',
      '--ink': '#1e1e1a',
      '--ink-soft': '#56554d',
      '--line': '#d7d4c9',
      '--accent': '#2f4f9e',
      '--accent-strong': '#223d80'
    }
  },
  {
    name: '宣纸（纸主题）',
    description: '宣纸暖底 + 宋体 + 纯 CSS 纹理，适合长文阅读。',
    colors: [
      { name: '纸面', value: '#efe7d6' },
      { name: '卡片', value: '#f7f1e4' },
      { name: '墨色', value: '#2a2318' },
      { name: '赭石', value: '#8a5a3b' },
      { name: '线条', value: '#d8cbb2' }
    ],
    tokens: {
      '--paper': '#efe7d6',
      '--surface': '#f7f1e4',
      '--ink': '#2a2318',
      '--ink-soft': '#5c5240',
      '--line': '#d8cbb2',
      '--accent': '#8a5a3b',
      '--accent-strong': '#6b4430'
    }
  },
  {
    name: '终端（暗主题）',
    description: '等宽栈 + 墨绿强调 + 硬圆角，极客风。',
    colors: [
      { name: '底色', value: '#0e1410' },
      { name: '面板', value: '#141c16' },
      { name: '前景', value: '#c9e0cc' },
      { name: '荧光绿', value: '#3fbf7f' },
      { name: '线条', value: '#2a3a2f' }
    ],
    tokens: {
      '--paper': '#0e1410',
      '--surface': '#141c16',
      '--ink': '#c9e0cc',
      '--ink-soft': '#8fae95',
      '--line': '#2a3a2f',
      '--accent': '#3fbf7f',
      '--accent-strong': '#2e9d67'
    }
  }
]

// tokensToCss 生成可直接粘贴的 CSS 变量文本，输入形如 { '--accent': '#2f4f9e' }。
export function tokensToCss(tokens) {
  if (!tokens || typeof tokens !== 'object') return ''
  const lines = Object.entries(tokens)
    .filter(([k, v]) => typeof k === 'string' && k.startsWith('--') && typeof v === 'string')
    .map(([k, v]) => `  ${k}: ${v};`)
  if (!lines.length) return ''
  return `:root {\n${lines.join('\n')}\n}`
}
