// 「本站性能卡」的数据来源分两侧：
//  - 内容侧是实时统计（/api/site 的 stats，文章/文档数随发布自己变）；
//  - 工程侧是人工实测后写死的常量（首访体积、CLS、测试数、Go 包数、提交数、部署形态）。
// 常量不会自己更新：每次改完站点要重新量一遍，再把 measuredAt 改到当月，
// 否则卡片上的数字会悄悄变成「曾经的成绩」。measuredAt 就是给访客的判断依据。
export const siteMetrics = Object.freeze({
  measuredAt: '2026-12',
  firstVisitKB: 106,
  cls: 0,
  // vitest 数随用例增长：这页上线时实测 140（原门面任务报告是 132，本轮新增
  // siteMetrics 的 8 条）。卡片上写的是「实测值」，所以取写入时才准的那个。
  vitest: 140,
  goPackages: 4,
  commits: 51,
  deploy: '单 Go 二进制 / Docker Compose'
})

// contentItems 只产出「有数才写」的内容条目：库里没有文章时不该出现「0 篇文章」。
export function contentItems(stats = {}) {
  const items = []
  const articles = Number(stats.articles) || 0
  if (articles > 0) items.push({ key: 'articles', label: '文章', value: `${articles} 篇` })
  const docs = Number(stats.docs) || 0
  if (docs > 0) items.push({ key: 'docs', label: '文档', value: `${docs} 篇` })
  const views = Number(stats.views) || 0
  if (views > 0) items.push({ key: 'views', label: '阅读', value: String(views) })
  return items
}

// engineeringItems 把常量摊平成卡面条目：label 是「量的是什么」，
// value 是数字本身，note 是一句人话解释（数字不解释就只是炫耀）。
export function engineeringItems(metrics = siteMetrics) {
  return [
    { key: 'firstVisit', label: '首访体积', value: `${metrics.firstVisitKB}KB`, note: '首屏 HTML + CSS + JS，压缩后' },
    { key: 'cls', label: 'CLS', value: String(metrics.cls), note: '首屏没有布局偏移' },
    { key: 'vitest', label: '前端测试', value: String(metrics.vitest), note: 'vitest 用例全绿' },
    { key: 'goPackages', label: 'Go 包', value: String(metrics.goPackages), note: 'go test ./... 覆盖' },
    { key: 'commits', label: '提交', value: String(metrics.commits), note: '上一轮门面升级的提交数' },
    { key: 'deploy', label: '部署', value: metrics.deploy, note: '一条命令上线' }
  ]
}
