// 知识地图布局：纯计算，无依赖。把内容按「创建年份分环 + 环内均分角度」摆到 SVG 坐标上。
// 这是力导向的简化替代：无需 d3，确定性输出便于单测与稳定渲染。
//
// 输入 nodes: [{ id, title, kind, createdAt, tags? }]
// 输出 { width, height, cx, cy, nodes:[{ id, x, y, r, ring, angle, ...node }] }
// 约束：节点上限 100（超出按 createdAt 取最近），孤岛节点与单节点都能正确处理。

export const MAP_LIMIT = 100
export const MAP_WIDTH = 900
export const MAP_HEIGHT = 640

function yearOf(createdAt) {
  if (!createdAt) return null
  const d = new Date(createdAt)
  if (Number.isNaN(d.getTime())) return null
  return d.getFullYear()
}

// layoutMap 计算节点坐标。空数组返回空 nodes（不报错）。
export function layoutMap(rawNodes, { limit = MAP_LIMIT } = {}) {
  const nodes = Array.isArray(rawNodes) ? rawNodes.filter((n) => n && n.id != null) : []
  const cx = MAP_WIDTH / 2
  const cy = MAP_HEIGHT / 2

  if (!nodes.length) {
    return { width: MAP_WIDTH, height: MAP_HEIGHT, cx, cy, nodes: [] }
  }

  // 超限时保留最近创建的节点（按 createdAt 倒序截断）。
  let picked = nodes
  if (nodes.length > limit) {
    picked = [...nodes]
      .sort((a, b) => new Date(b.createdAt || 0) - new Date(a.createdAt || 0))
      .slice(0, limit)
  }

  // 按年份分环：年份升序，最早的在内环。
  const years = [...new Set(picked.map((n) => yearOf(n.createdAt)).filter((y) => y != null))].sort((a, b) => a - b)
  const minRing = 0.35 // 内环半径占最大半径比例
  const maxRadius = Math.min(cx, cy) - 40
  const ringCount = Math.max(1, years.length)

  const byYear = new Map()
  for (const n of picked) {
    const y = yearOf(n.createdAt)
    const key = y == null ? 'unknown' : y
    if (!byYear.has(key)) byYear.set(key, [])
    byYear.get(key).push(n)
  }
  // unknown 年份放进最内环。
  const ringKeys = years.slice()
  if (byYear.has('unknown')) ringKeys.unshift('unknown')
  if (!ringKeys.length) ringKeys.push('unknown')

  const placed = []
  ringKeys.forEach((key, ringIndex) => {
    const group = byYear.get(key) || []
    const ratio = ringCount <= 1 ? 1 : minRing + ((1 - minRing) * ringIndex) / (ringCount - 1)
    const radius = maxRadius * ratio
    const count = group.length
    group.forEach((node, i) => {
      // 起始角错开每环，避免同列堆叠；均分一圈。
      const angle = (i / Math.max(1, count)) * Math.PI * 2 + ringIndex * 0.35
      placed.push({
        ...node,
        ring: ringIndex,
        radius,
        angle,
        x: cx + Math.cos(angle) * radius,
        y: cy + Math.sin(angle) * radius,
        r: node.kind === 'doc' ? 7 : 9
      })
    })
  })

  return { width: MAP_WIDTH, height: MAP_HEIGHT, cx, cy, nodes: placed }
}

// buildEdges 在节点间连边：共享任一标签即连一条线（去重、无自环）。
// 返回 [{ from, to }]，坐标由调用方按 id 从布局结果取。
export function buildEdges(nodes) {
  const edges = []
  if (!Array.isArray(nodes) || nodes.length < 2) return edges
  const tagIndex = new Map()
  nodes.forEach((node) => {
    for (const tag of node.tags || []) {
      if (!tagIndex.has(tag)) tagIndex.set(tag, [])
      tagIndex.get(tag).push(node.id)
    }
  })
  const seen = new Set()
  for (const ids of tagIndex.values()) {
    for (let i = 0; i < ids.length; i++) {
      for (let j = i + 1; j < ids.length; j++) {
        const a = Math.min(ids[i], ids[j])
        const b = Math.max(ids[i], ids[j])
        if (a === b) continue
        const key = `${a}-${b}`
        if (seen.has(key)) continue
        seen.add(key)
        edges.push({ from: a, to: b })
      }
    }
  }
  return edges
}
