import { describe, expect, it } from 'vitest'
import { contentItems, engineeringItems, siteMetrics } from './siteMetrics.js'

// 性能卡上的数字会被访客当成事实读，结构必须先钉住：字段齐全、数值是数值。
describe('siteMetrics 常量', () => {
  it('字段齐全且数值为数字', () => {
    for (const key of ['firstVisitKB', 'cls', 'vitest', 'goPackages', 'commits']) {
      expect(typeof siteMetrics[key], `${key} 应是数字`).toBe('number')
      expect(Number.isFinite(siteMetrics[key]), `${key} 应是有限数`).toBe(true)
    }
    expect(siteMetrics.deploy).toBeTruthy()
    expect(typeof siteMetrics.deploy).toBe('string')
  })

  it('标注了实测月份，形如 2026-12', () => {
    expect(siteMetrics.measuredAt).toMatch(/^\d{4}-\d{2}$/)
  })

  it('对象被冻结，运行时改不动实测值', () => {
    expect(Object.isFrozen(siteMetrics)).toBe(true)
  })
})

describe('engineeringItems', () => {
  it('每条都有 key/label/value，数值被格式化进 value', () => {
    const items = engineeringItems()
    expect(items.length).toBe(6)
    for (const item of items) {
      expect(item.key).toBeTruthy()
      expect(item.label).toBeTruthy()
      expect(String(item.value)).not.toBe('')
    }
    const firstVisit = items.find((item) => item.key === 'firstVisit')
    expect(firstVisit.value).toBe(`${siteMetrics.firstVisitKB}KB`)
    const deploy = items.find((item) => item.key === 'deploy')
    expect(deploy.value).toBe(siteMetrics.deploy)
  })

  it('注入的常量被如实采用', () => {
    const items = engineeringItems({ ...siteMetrics, firstVisitKB: 88, cls: 0.02 })
    expect(items.find((item) => item.key === 'firstVisit').value).toBe('88KB')
    expect(items.find((item) => item.key === 'cls').value).toBe('0.02')
  })
})

describe('contentItems', () => {
  it('只输出有数字的内容项', () => {
    expect(contentItems({})).toEqual([])
    expect(contentItems({ articles: 0, docs: 0 })).toEqual([])
  })

  it('文章/文档/阅读按各自口径输出', () => {
    const items = contentItems({ articles: 12, docs: 30, views: 1024 })
    expect(items.map((item) => item.key)).toEqual(['articles', 'docs', 'views'])
    expect(items[0].value).toBe('12 篇')
    expect(items[1].value).toBe('30 篇')
    expect(items[2].value).toBe('1024')
  })

  it('非法数字收敛成 0 而不是 NaN', () => {
    expect(contentItems({ articles: 'oops' })).toEqual([])
  })
})
