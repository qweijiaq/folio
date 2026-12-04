import { describe, expect, it } from 'vitest'
import { MAP_LIMIT, buildEdges, layoutMap } from './mapLayout.js'

describe('layoutMap', () => {
  it('空数据返回空 nodes，不报错', () => {
    const out = layoutMap([])
    expect(out.nodes).toEqual([])
    expect(out.width).toBeGreaterThan(0)
    expect(layoutMap(null).nodes).toEqual([])
  })

  it('单节点落在环上，坐标有限', () => {
    const out = layoutMap([{ id: 1, title: 'A', kind: 'article', createdAt: '2025-01-01T00:00:00Z' }])
    expect(out.nodes.length).toBe(1)
    const n = out.nodes[0]
    expect(Number.isFinite(n.x)).toBe(true)
    expect(Number.isFinite(n.y)).toBe(true)
    expect(n.x).toBeGreaterThanOrEqual(0)
  })

  it('按年份分环：不同年份 ring 不同', () => {
    const out = layoutMap([
      { id: 1, title: 'A', kind: 'article', createdAt: '2024-01-01T00:00:00Z' },
      { id: 2, title: 'B', kind: 'article', createdAt: '2026-01-01T00:00:00Z' }
    ])
    const rings = new Set(out.nodes.map((n) => n.ring))
    expect(rings.size).toBe(2)
  })

  it('超过上限时截断到 limit', () => {
    const many = Array.from({ length: MAP_LIMIT + 20 }, (_, i) => ({
      id: i + 1,
      title: `N${i}`,
      kind: 'article',
      createdAt: `202${(i % 5) + 1}-01-01T00:00:00Z`
    }))
    expect(layoutMap(many).nodes.length).toBe(MAP_LIMIT)
  })

  it('孤岛节点（无标签）仍正常布局', () => {
    const out = layoutMap([{ id: 9, title: '孤岛', kind: 'doc', createdAt: '2025-06-01T00:00:00Z' }])
    expect(out.nodes.length).toBe(1)
  })
})

describe('buildEdges', () => {
  it('共享标签连边、去重、无自环', () => {
    const nodes = [
      { id: 1, tags: ['go'] },
      { id: 2, tags: ['go', 'web'] },
      { id: 3, tags: ['web'] },
      { id: 4, tags: [] }
    ]
    const edges = buildEdges(nodes)
    // 1-2(go), 2-3(web)
    expect(edges).toEqual([
      { from: 1, to: 2 },
      { from: 2, to: 3 }
    ])
  })

  it('空/单节点无连边', () => {
    expect(buildEdges([])).toEqual([])
    expect(buildEdges([{ id: 1, tags: ['x'] }])).toEqual([])
  })
})
