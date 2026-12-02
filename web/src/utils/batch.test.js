import { describe, expect, it } from 'vitest'
import {
  beginBatchRun,
  chapterDedupeKey,
  createBatchCursor,
  finishBatchRun,
  markChapterCreated,
  markChapterFailed,
  scopeDedupeKey,
} from './batch'

describe('批量发布续传游标', () => {
  it('首轮生成 batchId 并从第 0 章开始，幂等键为批次号-章节下标', () => {
    let n = 0
    const cursor = createBatchCursor()
    expect(beginBatchRun(cursor, () => `batch-${(n += 1)}`)).toBe(0)
    expect(cursor.batchId).toBe('batch-1')
    expect(n).toBe(1)
    expect(chapterDedupeKey(cursor, 2)).toBe('batch-1-2')
    expect(scopeDedupeKey(cursor, 'root')).toBe('batch-1-root')
    expect(scopeDedupeKey(cursor, 'section')).toBe('batch-1-section')
  })

  it('失败后重试沿用同一批 dedupe 键：batchId 不变，从失败章节续跑且带入已完成数', () => {
    let n = 0
    const cursor = createBatchCursor()
    beginBatchRun(cursor, () => `batch-${(n += 1)}`)
    markChapterCreated(cursor, { doc: { id: 1 } })
    markChapterCreated(cursor, { doc: { id: 2 } })
    markChapterFailed(cursor, 2)
    expect(cursor.failedAt).toBe(2)
    expect(beginBatchRun(cursor, () => `batch-${(n += 1)}`)).toBe(2)
    expect(cursor.batchId).toBe('batch-1')
    expect(n).toBe(1) // 不再新开批次，同批章节复用同组 dedupe 键
    expect(cursor.created).toBe(2) // 前 2 章已完成，计数从续跑点起步
    expect(chapterDedupeKey(cursor, 2)).toBe('batch-1-2')
  })

  it('deduped 响应不重复累加 created 计数', () => {
    const cursor = createBatchCursor()
    beginBatchRun(cursor, () => 'b')
    markChapterCreated(cursor, { doc: { id: 1 }, deduped: true })
    expect(cursor.created).toBe(0)
    markChapterCreated(cursor, { doc: { id: 2 } })
    expect(cursor.created).toBe(1)
  })

  it('整批成功后清批，下一轮新开 batchId', () => {
    let n = 0
    const cursor = createBatchCursor()
    beginBatchRun(cursor, () => `batch-${(n += 1)}`)
    markChapterFailed(cursor, 1)
    finishBatchRun(cursor)
    expect(cursor).toEqual(createBatchCursor())
    beginBatchRun(cursor, () => `batch-${(n += 1)}`)
    expect(cursor.batchId).toBe('batch-2')
  })

  it('批次号丢失时视为新轮，不带空键续跑', () => {
    const cursor = createBatchCursor()
    cursor.batchId = ''
    cursor.failedAt = 3
    expect(beginBatchRun(cursor, () => 'fresh')).toBe(0)
    expect(cursor.batchId).toBe('fresh')
    expect(cursor.failedAt).toBe(-1)
  })
})
