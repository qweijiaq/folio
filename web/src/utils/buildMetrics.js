// 构建产物体积统计的纯逻辑（scripts/build-metrics.mjs 只做文件 IO）。
// 这里只处理「字符串/数字 → 结论」，node 环境可测，不需要真构建。

// chunk 文件名形如 Home-BZ7B5pvd.js / MarkdownView-CAeWCdDG.css。
// 前缀是打包器给的语义名，contenthash 每次构建都变，所以归属只按前缀映射，
// 绝不硬编码完整文件名。
const ROUTE_MAP = {
  Home: '/',
  Articles: '/articles',
  ArticleDetail: '/articles/:id',
  SeriesList: '/series',
  SeriesDetail: '/series/:id',
  Docs: '/docs',
  DocDetail: '/docs/:id',
  Search: '/search',
  About: '/about',
  Profile: '/u/:username',
  Login: '/login',
  Register: '/register',
  Forgot: '/forgot',
  Write: '/write',
  WriteImport: '/write?import=1',
  Messages: '/messages',
  Ask: '/search/ask',
  Me: '/me',
  Admin: '/admin',
  NotFound: '404'
}

// 组件级共享 chunk（非路由）→ 单独一档，页面里标注「共享」。
export function routeOf(fileName) {
  const base = String(fileName || '').replace(/\.(js|css)$/, '')
  const prefix = base.split('-')[0]
  if (ROUTE_MAP[prefix]) return ROUTE_MAP[prefix]
  if (/^[A-Z]/.test(prefix)) return '共享组件'
  return '入口/运行时'
}

// 从入口 chunk 源码里找静态 import 的本地 chunk：只认 `from"./x.js"` 与 `import"./x.js"`，
// 不跟随 `import(...)` 动态导入（那就是按路由拆出去的部分，不该算进首屏）。
export function parseStaticImports(code) {
  const text = String(code || '')
  const found = new Set()
  const fromPattern = /from\s*["']\.\/([^"']+\.js)["']/g
  const barePattern = /(?:^|[;\s])import\s*["']\.\/([^"']+\.js)["']/g
  for (const pattern of [fromPattern, barePattern]) {
    let match
    while ((match = pattern.exec(text)) !== null) found.add(match[1])
  }
  return Array.from(found)
}

// kbOf 将字节数换算为 KB。
export function kbOf(bytes) {
  return Math.round((Number(bytes) || 0) / 1024)
}

// 从入口出发沿静态 import 求闭包（文件名集合）。chunks: [{ name, code }]。
// 动态 import 的目标不在闭包里——那正是按路由拆出去、首访不下载的部分。
// 注意：Vite 的入口把动态 import 写成 __vite__mapDeps 预载表，静态闭包只覆盖
// 真正同步依赖的那部分；首访真实下载集以 index.html 的标签为准（见 parseIndexAssets）。
export function staticClosure(entry, chunks) {
  const byName = new Map((Array.isArray(chunks) ? chunks : []).map((chunk) => [chunk.name, chunk]))
  const seen = new Set()
  const queue = entry ? [entry] : []
  while (queue.length) {
    const name = queue.shift()
    if (!name || seen.has(name)) continue
    seen.add(name)
    const chunk = byName.get(name)
    if (!chunk) continue
    for (const dep of parseStaticImports(chunk.code)) {
      if (!seen.has(dep)) queue.push(dep)
    }
  }
  return seen
}

// 解析 dist/index.html 里首帧会下载的资源文件名：入口 module 脚本、
// modulepreload 预载块、样式表。Vite 在构建时把首屏 chunk 写进这些标签，
// 比从 JS 文本反推动态导入更可靠。
export function parseIndexAssets(html) {
  const text = String(html || '')
  const names = []
  const seen = new Set()
  const patterns = [
    /<script[^>]+type=["']module["'][^>]+src=["']\/?(assets\/[^"']+\.js)["']/g,
    /<link[^>]+rel=["']modulepreload["'][^>]+href=["']\/?(assets\/[^"']+\.js)["']/g,
    /<link[^>]+rel=["']stylesheet["'][^>]+href=["']\/?(assets\/[^"']+\.css)["']/g
  ]
  for (const pattern of patterns) {
    let match
    while ((match = pattern.exec(text)) !== null) {
      const name = match[1].replace(/^assets\//, '')
      if (!seen.has(name)) {
        seen.add(name)
        names.push(name)
      }
    }
  }
  return names
}

// 首访体积 = index.html + 首屏资源集合的 gzip 之和。
// assets: parseIndexAssets 的结果；chunks: [{ name, gzip }]。
export function firstVisitBytes(htmlGzip, assets, chunks) {
  const byName = new Map((Array.isArray(chunks) ? chunks : []).map((chunk) => [chunk.name, chunk]))
  let total = Number(htmlGzip) || 0
  for (const name of Array.isArray(assets) ? assets : []) {
    total += Number(byName.get(name)?.gzip) || 0
  }
  return total
}

// formatChunk 格式化构建产物中各分块的大小。
export function formatChunk(chunk) {
  return {
    ...chunk,
    rawKB: kbOf(chunk.raw),
    gzipKB: kbOf(chunk.gzip),
    route: routeOf(chunk.name)
  }
}
