// 最近访问：localStorage 记录最近打开过的内容，供命令面板「最近」分组。
// 上限 5 条、按最新在前、同路径去重；坏 JSON 安全回退空数组。
const KEY = 'folio.recentVisits'
const LIMIT = 5

function readRaw() {
  try {
    const raw = localStorage.getItem(KEY)
    if (!raw) return []
    const parsed = JSON.parse(raw)
    return Array.isArray(parsed) ? parsed : []
  } catch {
    return []
  }
}

export function getRecentVisits() {
  return readRaw().filter((item) => item && item.path && item.title)
}

// 记录一次访问：同 path 去重后插到最前，截断到 5 条。
export function recordVisit({ path, title, kind }) {
  if (!path || !title) return
  // 只记内容详情页，列表/首页/设置之类不进最近访问。
  if (!/^\/(articles|docs)\/\d+/.test(path)) return
  const list = readRaw().filter((item) => item.path !== path)
  list.unshift({ path, title, kind: kind || '', at: Date.now() })
  try {
    localStorage.setItem(KEY, JSON.stringify(list.slice(0, LIMIT)))
  } catch {
    /* 存储不可用时静默 */
  }
}

export function clearRecentVisits() {
  try {
    localStorage.removeItem(KEY)
  } catch {
    /* ignore */
  }
}
