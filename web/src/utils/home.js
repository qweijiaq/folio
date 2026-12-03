// 首页分层去重：curated（推荐先读）与 recent（最近文章）在后端允许重叠。
//
// 为什么不在后端排除：小站（文章 ≤ 6 篇）的 recent 取 6 篇就覆盖了全部文章，
// 后端一排除，curated 直接变空，「推荐先读」整层消失——那恰恰是最需要推荐的场景。
// 所以后端各查各的，由前端在渲染 recent 前剔除已出现在 curated 里的条目：
// 小站得到「curated 3 篇 + recent 余量」，大站两层零重复。
//
// featured（hero 置顶卡）同样要排除：置顶那篇几乎必然也在 recent 前几位，
// 不排除就会在首屏同一屏里出现两次。featured 由层里传 id 或整条对象。
export function dedupeRecent(recent, curated, featured) {
  if (!Array.isArray(recent)) return []
  const ids = new Set()
  for (const doc of Array.isArray(curated) ? curated : []) {
    if (doc?.id != null) ids.add(doc.id)
  }
  // featured 允许传 id 或整条对象：调用处手上有什么就传什么；空对象视同未设置。
  const featuredId = featured && typeof featured === 'object' ? featured.id : featured
  if (featuredId != null) ids.add(featuredId)
  // 没有 id 的条目（理论上不会有）保留，避免被 undefined 的集合键误伤。
  return recent.filter((doc) => doc?.id == null || !ids.has(doc.id))
}
