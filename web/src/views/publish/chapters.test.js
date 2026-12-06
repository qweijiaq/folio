import { describe, expect, it } from 'vitest'
import {
  compareChapterNames,
  parentBlockedMessage,
  reviewTargets,
  sortChapterEntries,
  unpublishedParent
} from './chapters'

describe('章序自然排序', () => {
  it('数值片段按大小比较，"10" 排在 "2" 后面', () => {
    expect(compareChapterNames('chapters/2.md', 'chapters/10.md')).toBeLessThan(0)
    expect(compareChapterNames('chapters/10.md', 'chapters/2.md')).toBeGreaterThan(0)
    expect(compareChapterNames('chapters/9.md', 'chapters/10.md')).toBeLessThan(0)
  })

  it('多位数字、前导零与混合文本都按自然序', () => {
    const sorted = sortChapterEntries([
      { name: 'chapters/10.md' },
      { name: 'chapters/2.md' },
      { name: 'chapters/1.md' },
      { name: 'chapters/21.md' }
    ]).map((item) => item.name)
    expect(sorted).toEqual(['chapters/1.md', 'chapters/2.md', 'chapters/10.md', 'chapters/21.md'])
    // 数值相同（2 与 02）时短的在前，保持稳定顺序。
    expect(compareChapterNames('ch/2.md', 'ch/02.md')).toBeLessThan(0)
    // 数字片段排在纯文本前，便于 cover.md 之类的非编号文件沉底。
    expect(compareChapterNames('ch/1.md', 'ch/cover.md')).toBeLessThan(0)
  })

  it('不改动入参数组', () => {
    const entries = [{ name: 'b/10.md' }, { name: 'b/2.md' }]
    sortChapterEntries(entries)
    expect(entries.map((item) => item.name)).toEqual(['b/10.md', 'b/2.md'])
  })
})

describe('逐章审校目标', () => {
  it('多章节时每章都是审校目标，而不是只审第一章', () => {
    const targets = reviewTargets(
      [
        { title: '第一章', content: 'a' },
        { title: '第二章', content: 'b' },
        { title: '第三章', content: 'c' }
      ],
      'a'
    )
    expect(targets.map((item) => item.content)).toEqual(['a', 'b', 'c'])
    expect(targets.map((item) => item.title)).toEqual(['第一章', '第二章', '第三章'])
  })

  it('单篇时审校目标就是正文', () => {
    expect(reviewTargets([], '# 正文')).toEqual([{ index: -1, title: '', content: '# 正文' }])
    expect(reviewTargets([{ title: '唯一', content: 'x' }], 'y')).toEqual([
      { index: -1, title: '', content: 'y' }
    ])
  })
})

describe('上级文档状态校验', () => {
  const docs = [
    { id: 1, title: '读书笔记', parentID: null, status: 'published' },
    { id: 2, title: '草稿分区', parentID: null, status: 'draft' },
    { id: 3, title: '已发分区', parentID: 1, status: 'published' }
  ]

  it('草稿父文档会拦住发布子章', () => {
    const blocked = unpublishedParent(docs, { autoTree: false, parentID: 2 })
    expect(blocked?.id).toBe(2)
    expect(parentBlockedMessage(blocked)).toContain('草稿分区')
  })

  it('已发布父文档不拦，未选父文档也不拦', () => {
    expect(unpublishedParent(docs, { autoTree: false, parentID: 1 })).toBeNull()
    expect(unpublishedParent(docs, { autoTree: false, parentID: null })).toBeNull()
  })

  it('自动建树时按顶级/上级标题匹配已有节点判定状态', () => {
    expect(unpublishedParent(docs, { autoTree: true, rootTitle: '草稿分区', sectionTitle: '' })?.id).toBe(2)
    expect(unpublishedParent(docs, { autoTree: true, rootTitle: '读书笔记', sectionTitle: '已发分区' })).toBeNull()
    // 标题不存在于已有文档 → 会新建（published），不拦。
    expect(unpublishedParent(docs, { autoTree: true, rootTitle: '全新目录', sectionTitle: '' })).toBeNull()
  })

  it('缺少 status 的目录树条目视为已发布，避免误拦', () => {
    const tree = [{ id: 9, title: '目录节点', parentID: null }]
    expect(unpublishedParent(tree, { autoTree: false, parentID: 9 })).toBeNull()
  })
})
