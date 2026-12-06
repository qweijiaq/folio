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
      { label: '知识图谱', to: '/graph' },
      { label: '报告', to: '/reports' }
    ]
  },
  {
    group: '工具',
    items: [
      { label: '链接导航', to: '/links' },
      { label: '变更日志', to: '/changelog' },
      { label: '配色方案', to: '/color-schemes' },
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

// ---- 资源归属：头部「资源」按钮的高亮判定 ----
//
// 主导航五项与 /series 各有自己的高亮归属（/series 归「知识库」，见 App.vue 的
// isNavActive）；/admin、/me、/write 这类 staffOnly / needsAuth 项是账号与创作入口，
// 不是内容浏览。两组都不算「资源」，否则同一屏会亮两个导航项、或在后台亮着资源。
const navOwnedPaths = new Set(['/articles', '/docs', '/projects', '/timeline', '/about', '/series'])

// 工具组里这三个入口虽也在 siteMenu 里，但都不是内容浏览、不靠「资源」定位：
// /weekly 是订阅类，/color-schemes 是设计 Token 展示页（工具语义，落地页也没有
// 「首页 / 资源」面包屑）。资源区只认十个内容浏览页，这张豁免表让判定口径与走查
// 结论一致。
// /search 不在清单里（它由搜索图标、/ 与 ⌘K 进入，浮层是快速跳转、/search 是
// 完整搜索页，无需在资源下拉里再占一格），这里保留豁免项只为兜住直接传参的调用方。
const notResourcePaths = new Set(['/search', '/weekly', '/color-schemes'])

/** 属于「资源」区的公开入口路径（清单顺序，去重由 siteMenu 保证）。 */
export const resourcePaths = siteMenu
  .flatMap((group) => group.items)
  .filter(
    (item) =>
      !item.external && !item.staffOnly && !item.needsAuth && !navOwnedPaths.has(item.to) && !notResourcePaths.has(item.to)
  )
  .map((item) => item.to)

/** 当前路径命中的资源入口（最长前缀优先），未命中返回空串。 */
export function resourcePathOf(path) {
  if (!path) return ''
  const clean = String(path).split(/[?#]/)[0].replace(/\/+$/, '') || '/'
  return (
    resourcePaths
      .filter((to) => clean === to || clean.startsWith(`${to}/`))
      .sort((a, b) => b.length - a.length)[0] || ''
  )
}

/**
 * 当前路径的「资源」区归属：整段前缀匹配（/media/video 算资源库），
 * 但不认 /mediafoo 这种同前缀的邻居路径。路由 path 不带 query/hash，
 * 这里仍然先剥掉，便于测试与被复用时容错。
 */
export function isResourceRoute(path) {
  return Boolean(resourcePathOf(path))
}

/**
 * 资源页面包屑：首页 / 资源 / 当前入口名。
 * 名称按命中的入口从清单反查（/media/image 这类子路径回落到 /media 的「资源库」），
 * 未命中时末级省略，只剩前两级，不会渲染出一条「首页 / 资源 / 」。
 */
export function resourceCrumbs(path) {
  const label = menuLabelOf(resourcePathOf(path))
  return [
    { label: '首页', to: '/' },
    { label: '资源' },
    { label }
  ].filter((item) => item.label)
}
