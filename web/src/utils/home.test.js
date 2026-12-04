import { describe, expect, it } from 'vitest'
import { dedupeRecent } from './home'

describe('首页 recent 去重', () => {
  const doc = (id) => ({ id, title: `文章 ${id}` })

  it('curated 为空时原样返回 recent（小站首次访问没有精选候选）', () => {
    const recent = [doc(1), doc(2)]
    expect(dedupeRecent(recent, [])).toEqual(recent)
    expect(dedupeRecent(recent, undefined)).toEqual(recent)
  })

  it('curated 完全覆盖 recent 时返回空数组（不留下重复卡片）', () => {
    const recent = [doc(1), doc(2), doc(3)]
    expect(dedupeRecent(recent, [doc(1), doc(2), doc(3)])).toEqual([])
  })

  it('无重叠时原样返回，保持后端给出的时间倒序', () => {
    const recent = [doc(4), doc(5)]
    expect(dedupeRecent(recent, [doc(1), doc(2), doc(3)])).toEqual(recent)
  })

  it('部分重叠只剔除交集并保留其余顺序（小站：curated 3 篇 + recent 余量）', () => {
    const recent = [doc(1), doc(2), doc(3), doc(4)]
    expect(dedupeRecent(recent, [doc(2), doc(4)])).toEqual([doc(1), doc(3)])
  })

  it('非数组输入不抛错', () => {
    expect(dedupeRecent(null, [doc(1)])).toEqual([])
    expect(dedupeRecent(undefined, [])).toEqual([])
  })

  it('排除置顶（featured）：传 id 或整条对象都能剔除', () => {
    const recent = [doc(1), doc(2), doc(3)]
    expect(dedupeRecent(recent, [doc(2)], 3)).toEqual([doc(1)])
    expect(dedupeRecent(recent, [doc(2)], doc(3))).toEqual([doc(1)])
  })

  it('featured 未设置时不影响既有去重结果', () => {
    const recent = [doc(1), doc(2), doc(3)]
    expect(dedupeRecent(recent, [doc(2)], undefined)).toEqual([doc(1), doc(3)])
    expect(dedupeRecent(recent, [], null)).toEqual(recent)
    expect(dedupeRecent(recent, [], {})).toEqual(recent)
  })
})
