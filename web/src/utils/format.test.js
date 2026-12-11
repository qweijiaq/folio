import { describe, expect, it, vi } from 'vitest'
import {
  dateTimeShort,
  formatBytes,
  formatCodeGroups,
  formatDate,
  formatDuration,
  formatNumber,
  readingTime,
  roleLabel,
  shortDate,
  timeAgo,
  truncateMiddle
} from './format'

describe('format utilities', () => {
  it('formats dates and invalid values', () => {
    expect(formatDate('2024-03-05T12:00:00')).toBe('2024 年 3 月 5 日')
    expect(shortDate('2024-03-05T12:00:00')).toBe('2024.03.05')
    expect(formatDate('not-a-date')).toBe('')
    expect(shortDate('')).toBe('')
  })

  it('formats short date-time with padded clock', () => {
    expect(dateTimeShort('2024-03-05T09:07:00')).toBe('2024.03.05 09:07')
    expect(dateTimeShort('2024-03-05T12:00:00')).toBe('2024.03.05 12:00')
    expect(dateTimeShort('not-a-date')).toBe('')
    expect(dateTimeShort('')).toBe('')
    expect(dateTimeShort(null)).toBe('')
  })

  it('describes relative time', () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2024-03-05T12:00:00Z'))
    expect(timeAgo('2024-03-05T11:59:30Z')).toBe('刚刚')
    expect(timeAgo('2024-03-05T11:55:00Z')).toBe('5 分钟前')
    expect(timeAgo('2024-03-05T10:00:00Z')).toBe('2 小时前')
    expect(timeAgo('2024-03-02T12:00:00Z')).toBe('3 天前')
    expect(timeAgo('2023-12-01T12:00:00Z')).toBe('2023.12.01')
    vi.useRealTimers()
  })

  it('shortens numbers and bytes', () => {
    expect(formatNumber(999)).toBe('999')
    expect(formatNumber(1200)).toBe('1.2k')
    expect(formatNumber(10000)).toBe('1w')
    expect(formatBytes(512)).toBe('512 B')
    expect(formatBytes(1024)).toBe('1.0 KB')
    expect(formatBytes(1536)).toBe('1.5 KB')
    expect(formatBytes(10 * 1024)).toBe('10 KB')
    expect(formatBytes(1024 * 1024)).toBe('1.0 MB')
  })

  it('estimates reading time and labels roles', () => {
    expect(readingTime('')).toBe(1)
    expect(readingTime('字'.repeat(800))).toBe(2)
    expect(roleLabel('super_admin')).toBe('超级管理员')
    expect(roleLabel('admin')).toBe('管理员')
    expect(roleLabel('user')).toBe('读者')
  })

  it('formats media duration as m:ss', () => {
    expect(formatDuration(65)).toBe('1:05')
    expect(formatDuration(0)).toBe('0:00')
    expect(formatDuration(9)).toBe('0:09')
    expect(formatDuration(600)).toBe('10:00')
    expect(formatDuration(-3)).toBe('0:00')
    expect(formatDuration('bad')).toBe('0:00')
  })

  it('groups long codes and numbers every 4 characters', () => {
    expect(formatCodeGroups('123456789012')).toBe('1234 5678 9012')
    expect(formatCodeGroups('1234 5678 90')).toBe('1234 5678 90')
    expect(formatCodeGroups('folio_abcd1234efgh')).toBe('folio_ abcd 1234 efgh')
    expect(formatCodeGroups('')).toBe('')
  })

  it('truncates long filenames from the middle while preserving start and extension', () => {
    expect(truncateMiddle('short.pdf', 24)).toBe('short.pdf')
    const out = truncateMiddle('2026-annual-architecture-review-final-v3.pdf', 24)
    expect(out).toContain('…')
    expect(out.startsWith('2026-annual')).toBe(true)
    expect(out.endsWith('.pdf')).toBe(true)
    expect(Array.from(out).length).toBeLessThanOrEqual(24)

    const plain = truncateMiddle('abcdefghijklmnopqrstuvwxyz0123456789', 16)
    expect(plain).toContain('…')
    expect(plain.startsWith('abcdef')).toBe(true)
    expect(plain.endsWith('56789')).toBe(true)
  })
})
