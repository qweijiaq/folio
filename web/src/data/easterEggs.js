// 命令面板彩蛋词：命中后在这些落点上插一条特殊结果，引导探索。
// 彩蛋词刻意避开常见技术词，避免干扰正常搜索。落点带 staff 标记的项按权限过滤。
export const EASTER_EGGS = [
  { word: '摸鱼', label: '摸鱼指南', hint: '去关于页看看这个人平时在做什么', to: { name: 'about' }, toast: '鱼摸到了，去关于页坐坐。' },
  { word: 'folio', label: '这是 Folio', hint: '看代码考古：这些功能是怎么长出来的', to: { name: 'code-history' }, staff: true, toast: '欢迎来到代码考古。' },
  { word: 'konami', label: 'Konami 秘密', hint: '↑↑↓↓←→←→BA，试试看', to: { name: 'about' }, toast: '在页面任意空白处输入那串方向键吧。' },
  { word: '彩蛋', label: '彩蛋清单', hint: '构建地图：这个站是怎么打包的', to: { name: 'build-map' }, staff: true, toast: '彩蛋不止一个，慢慢逛。' },
  { word: '手绘', label: '手绘引擎', hint: '构建地图与代码考古里都有它的影子', to: { name: 'build-map' }, staff: true, toast: '所有封面、头像都是手绘生成。' },
  { word: '源码', label: '看源码', hint: '代码考古：三个文件的提交演进', to: { name: 'code-history' }, staff: true, toast: '源码就在 GitHub 上。' }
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
