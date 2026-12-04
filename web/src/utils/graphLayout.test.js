import { describe, expect, it } from 'vitest'
import { layoutGraph } from './graphLayout.js'

const nodes = [
  { id: 1, title: '甲', kind: 'article' },
  { id: 2, title: '乙', kind: 'article' },
  { id: 3, title: '丙', kind: 'doc' },
  { id: 4, title: '丁', kind: 'doc' }
]

describe('layoutGraph', () => {
  it('同输入同坐标（确定性）', () => {
    const a = layoutGraph(nodes, { width: 600, height: 400 })
    const b = layoutGraph(nodes, { width: 600, height: 400 })
    expect(a.points.map((p) => [p.id, p.x, p.y])).toEqual(b.points.map((p) => [p.id, p.x, p.y]))
  })

  it('所有节点都有坐标且落在画布内', () => {
    const { points, width, height } = layoutGraph(nodes, { width: 600, height: 400 })
    expect(points).toHaveLength(4)
    for (const p of points) {
      expect(Number.isFinite(p.x)).toBe(true)
      expect(Number.isFinite(p.y)).toBe(true)
      expect(p.x).toBeGreaterThanOrEqual(-1)
      expect(p.x).toBeLessThanOrEqual(width + 1)
      expect(p.y).toBeGreaterThanOrEqual(-1)
      expect(p.y).toBeLessThanOrEqual(height + 1)
    }
  })

  it('不同 kind 落在不同环半径上', () => {
    const { points } = layoutGraph(nodes, { width: 600, height: 400 })
    const cx = 300
    const cy = 200
    const radius = (p) => Math.hypot(p.x - cx, p.y - cy)
    const article = points.find((p) => p.kind === 'article')
    const doc = points.find((p) => p.kind === 'doc')
    expect(radius(article)).toBeGreaterThan(radius(doc))
  })

  it('空输入返回空点集', () => {
    const { points } = layoutGraph([], { width: 600, height: 400 })
    expect(points).toHaveLength(0)
    expect(layoutGraph(null).points).toHaveLength(0)
  })
})
