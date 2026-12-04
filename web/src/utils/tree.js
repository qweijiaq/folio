export function buildTree(items = []) {
  const map = new Map()
  items.forEach((item) => map.set(item.id, { ...item, children: [] }))
  const roots = []
  map.forEach((node) => {
    if (node.parentID && map.has(node.parentID)) {
      map.get(node.parentID).children.push(node)
    } else {
      roots.push(node)
    }
  })
  const sortNodes = (nodes) => {
    nodes.sort((a, b) => (a.sort || 0) - (b.sort || 0) || a.id - b.id)
    nodes.forEach((node) => sortNodes(node.children))
  }
  sortNodes(roots)
  return roots
}

export function flattenTree(nodes = [], depth = 0, out = []) {
  nodes.forEach((node) => {
    out.push({ ...node, depth })
    flattenTree(node.children || [], depth + 1, out)
  })
  return out
}

// findPath 返回从根到目标节点的路径（含自身）。items 是扁平列表（/api/doc-tree）。
// 带循环防护：同一节点不重复入栈，遇到父链成环时安全返回已走过的部分。
export function findPath(items, targetId) {
  const list = Array.isArray(items) ? items : []
  const byId = new Map(list.map((item) => [item.id, item]))
  const target = byId.get(Number(targetId))
  if (!target) return []
  const path = []
  const seen = new Set()
  let current = target
  while (current && !seen.has(current.id)) {
    seen.add(current.id)
    path.unshift(current)
    current = current.parentID ? byId.get(Number(current.parentID)) : null
  }
  return path
}
