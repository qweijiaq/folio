// 全站入口清单：头部资源下拉、移动端菜单与 footer 的唯一数据源。
// 分组顺序即展示顺序。
// 项级标记：staffOnly 只对 staff 展示；needsAuth 只对已登录用户展示（公开路由但需登录才有内容）。
export const siteMenu = [
  {
    group: '读',
    items: [
      { label: '全部文章', to: '/articles' },
      { label: '知识库', to: '/docs' },
      { label: '书单影音', to: '/reading' },
      { label: '问答', to: '/faq' }
    ]
  },
  {
    group: '看',
    items: [
      { label: '资源库', to: '/media' },
      { label: '项目墙', to: '/projects' },
      { label: '时间线', to: '/timeline' },
      { label: '合集', to: '/series' },
      { label: '策展', to: '/collections' }
    ]
  },
  {
    group: '玩',
    items: [
      { label: '留言墙', to: '/shouts' },
      { label: '提问箱', to: '/questions' },
      { label: '知识地图', to: '/knowledge-map' },
      { label: '报告', to: '/reports' }
    ]
  },
  {
    group: '工具',
    items: [
      { label: '链接导航', to: '/links' },
      { label: '变更日志', to: '/changelog' },
      { label: '搜索', to: '/search' },
      { label: '邮件周报', to: '/weekly' },
      { label: '关于本站', to: '/about' },
      { label: 'RSS 订阅', to: '/feed.xml', external: true }
    ]
  },
  {
    group: '参与',
    items: [
      { label: '写文章', to: '/write', staffOnly: true },
      { label: '发布助手', to: '/publish', staffOnly: true },
      { label: '管理后台', to: '/admin', staffOnly: true },
      { label: '消息', to: '/messages', needsAuth: true },
      { label: '我的主页', to: '/me', needsAuth: true },
      { label: '问 AI', to: '/ask', needsAuth: true }
    ]
  }
]

// footer 第一列只保留核心五链，其余入口交给头部资源区。
export const coreFooter = ['/articles', '/docs', '/projects', '/timeline', '/about']

const labelIndex = new Map()
for (const group of siteMenu) {
  for (const item of group.items) {
    if (!labelIndex.has(item.to)) labelIndex.set(item.to, item.label)
  }
}

/** 按路径取入口名称，未知路径返回空串。 */
export function menuLabelOf(to) {
  if (!to) return ''
  return labelIndex.get(to) || ''
}
