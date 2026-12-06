// 命令面板彩蛋词：命中后在这些落点上插一条特殊结果，引导探索。
// 彩蛋词刻意避开常见技术词，避免干扰正常搜索。落点带 staff 标记的项按权限过滤。
export const EASTER_EGGS = [
  { word: '摸鱼', label: '摸鱼指南', hint: '去关于页看看这个人平时在做什么', to: { name: 'about' }, toast: '鱼摸到了，去关于页坐坐。' },
  { word: 'konami', label: 'Konami 秘密', hint: '↑↑↓↓←→←→BA，试试看', to: { name: 'about' }, toast: '在页面任意空白处输入那串方向键吧。' }
]

// 按查询匹配彩蛋：trim + 大小写不敏感；staff=false 时过滤掉 staff 项。
export function matchEgg(query, { staff = false } = {}) {
  const q = String(query || '').trim().toLowerCase()
  if (!q) return null
  return EASTER_EGGS.find((egg) => {
    if (egg.staff && !staff) return false
    return q === egg.word || q.includes(egg.word)
  }) || null
}
