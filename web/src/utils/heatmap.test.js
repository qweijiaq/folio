import { describe, expect, it } from 'vitest'
import { buildWeeks, countDates, levelOf } from './heatmap.js'

describe('countDates', () => {
  it('按日期聚合提交数，忽略空行与非法行', () => {
    const log = '2026-12-04\n2026-12-04\n2026-12-03\n\nnot-a-date\n2026-12-01 10:00:00 +0800\n'
    expect(countDates(log)).toEqual({ '2026-12-04': 2, '2026-12-03': 1, '2026-12-01': 1 })
  })

  it('空输入返回空对象', () => {
    expect(countDates('')).toEqual({})
    expect(countDates(null)).toEqual({})
  })
})

describe('levelOf', () => {
  it('按 0 / 1 / 3 / 6+ 四档', () => {
    expect(levelOf(0)).toBe(0)
    expect(levelOf(1)).toBe(1)
    expect(levelOf(2)).toBe(1)
    expect(levelOf(3)).toBe(2)
    expect(levelOf(5)).toBe(2)
    expect(levelOf(6)).toBe(3)
    expect(levelOf(99)).toBe(3)
  })
})

describe('buildWeeks', () => {
  const today = new Date(2026, 11, 4) // 2026-12-04 周五

  it('固定 52 列 × 7 行，最后一周包含今天', () => {
    const { weeks } = buildWeeks({}, today)
    expect(weeks).toHaveLength(52)
    for (const week of weeks) expect(week).toHaveLength(7)
    const last = weeks[weeks.length - 1]
    expect(last.some((cell) => cell.date === '2026-12-04')).toBe(true)
    expect(last[5].date).toBe('2026-12-04')
  })

  it('缺日补零，今天的次数被计入', () => {
    const { weeks, total } = buildWeeks({ '2026-12-04': 3, '2026-12-01': 1 }, today)
    const flat = weeks.flat()
    expect(flat.find((cell) => cell.date === '2026-12-04').count).toBe(3)
    expect(flat.find((cell) => cell.date === '2026-12-04').level).toBe(2)
    expect(flat.find((cell) => cell.date === '2026-12-02').count).toBe(0)
    expect(total).toBe(4)
  })

  it('今天之后的日子标记 future，不计入总数', () => {
    const { weeks, total } = buildWeeks({ '2026-12-05': 10 }, today)
    const flat = weeks.flat()
    expect(flat.find((cell) => cell.date === '2026-12-05').future).toBe(true)
    expect(flat.find((cell) => cell.date === '2026-12-05').level).toBe(-1)
    expect(total).toBe(0)
  })

  it('跨年窗口从 52 周前的周日起', () => {
    const { from, to } = buildWeeks({}, new Date(2027, 0, 2)) // 2027-01-02 周六
    expect(to).toBe('2027-01-02')
    expect(from).toBe('2026-01-04')
  })

  it('同输入同输出（确定性）', () => {
    const a = buildWeeks({ '2026-11-01': 2 }, today)
    const b = buildWeeks({ '2026-11-01': 2 }, today)
    expect(a).toEqual(b)
  })
})
