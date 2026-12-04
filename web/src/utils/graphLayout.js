// 知识图谱的确定性布局：按 kind 分两簇、簇内按标题哈希定角度的环形排布。
// 不用力导向（会引依赖、可能卡），同输入永远同坐标，便于测试与稳定视觉。

function hashTitle(value) {
  let h = 2166136261
  const text = String(value || '')
  for (let i = 0; i < text.length; i += 1) {
    h ^= text.charCodeAt(i)
    h = Math.imul(h, 16777619)
  }
  return h >>> 0
}

// kind → 簇：article 在外环、doc 在内环；其它归入 doc 簇。
function clusterOf(kind) {
  return kind === 'article' ? 'article' : 'doc'
}

export function layoutGraph(nodes, { width = 640, height = 480 } = {}) {
  const list = Array.isArray(nodes) ? nodes : []
  const cx = width / 2
  const cy = height / 2
  const articleNodes = list.filter((n) => clusterOf(n.kind) === 'article')
  const docNodes = list.filter((n) => clusterOf(n.kind) === 'doc')
  const positions = {}

  placeCluster(articleNodes, cx, cy, Math.min(width, height) * 0.44, positions)
  placeCluster(docNodes, cx, cy, Math.min(width, height) * 0.22, positions)

  return {
    width,
    height,
    points: list.map((node) => ({
      ...node,
      x: positions[node.id]?.x ?? cx,
      y: positions[node.id]?.y ?? cy
    }))
  }
}

function placeCluster(nodes, cx, cy, radius, out) {
  if (!nodes.length) return
  // 按哈希排序，让同一簇内节点的角度稳定而非依赖接口顺序。
  const sorted = [...nodes].sort((a, b) => hashTitle(a.title) - hashTitle(b.title))
  const step = (Math.PI * 2) / Math.max(1, sorted.length)
  sorted.forEach((node, index) => {
    const angle = index * step - Math.PI / 2
    out[node.id] = {
      x: cx + Math.cos(angle) * radius,
      y: cy + Math.sin(angle) * radius
    }
  })
}
