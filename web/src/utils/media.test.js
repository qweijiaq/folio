import { describe, expect, it } from 'vitest'
import {
  ASSET_TYPE_ORDER,
  MEDIA_TYPES,
  isValidAssetType,
  mediaTypeConfig,
  parseExtra,
  prefixedTag,
  ratingFromTags
} from './media.js'

describe('media type config', () => {
  it('13 类资源类型全部有配置，且顺序表覆盖全部且不重复', () => {
    const keys = Object.keys(MEDIA_TYPES)
    expect(keys.length).toBe(13)
    expect([...ASSET_TYPE_ORDER].sort()).toEqual([...keys].sort())
    expect(new Set(ASSET_TYPE_ORDER).size).toBe(13)
  })

  it('每类配置字段完整', () => {
    for (const [type, cfg] of Object.entries(MEDIA_TYPES)) {
      expect(cfg.label, `${type} 缺少 label`).toBeTruthy()
      expect(cfg.icon, `${type} 缺少 icon`).toBeTruthy()
      expect(cfg.lightbox, `${type} 缺少 lightbox`).toBeTruthy()
      expect(typeof cfg.layout).toBe('string')
      expect(typeof cfg.aspect).toBe('number')
    }
  })

  it('image 配置为瀑布流，video 显示时长，wallpaper 显示分辨率', () => {
    expect(MEDIA_TYPES.image.layout).toBe('masonry')
    expect(MEDIA_TYPES.video.showDuration).toBe(true)
    expect(MEDIA_TYPES.wallpaper.showResolution).toBe(true)
  })

  it('mediaTypeConfig 对未知类型回落到 image 而非 undefined', () => {
    const fallback = mediaTypeConfig('bogus')
    expect(fallback).toBe(MEDIA_TYPES.image)
  })

  it('isValidAssetType 只认 13 类白名单', () => {
    expect(isValidAssetType('photo')).toBe(true)
    expect(isValidAssetType('bogus')).toBe(false)
    expect(isValidAssetType('')).toBe(false)
  })
})

describe('parseExtra', () => {
  it('空值与非法 JSON 返回空对象，不抛错', () => {
    expect(parseExtra('')).toEqual({})
    expect(parseExtra(null)).toEqual({})
    expect(parseExtra('{not json')).toEqual({})
    expect(parseExtra('[1,2,3]')).toEqual({})
  })

  it('合法对象解析正常，已是对象则原样返回', () => {
    expect(parseExtra('{"camera":"X100V"}')).toEqual({ camera: 'X100V' })
    const obj = { chapters: [{ time: 0, title: '开场' }] }
    expect(parseExtra(obj)).toBe(obj)
  })
})

describe('ratingFromTags', () => {
  it('解析 rating:1..5，忽略 0、6、非整数与缺失', () => {
    expect(ratingFromTags(['type:book', 'rating:5'])).toBe(5)
    expect(ratingFromTags(['rating:1'])).toBe(1)
    expect(ratingFromTags(['rating:0'])).toBe(0)
    expect(ratingFromTags(['rating:6'])).toBe(0)
    expect(ratingFromTags(['rating:3.5'])).toBe(0)
    expect(ratingFromTags(['rating:abc'])).toBe(0)
    expect(ratingFromTags([])).toBe(0)
    expect(ratingFromTags(undefined)).toBe(0)
  })
})

describe('prefixedTag', () => {
  it('取指定前缀的值，支持带不带冒号', () => {
    expect(prefixedTag(['type:movie', 'rating:4'], 'type')).toBe('movie')
    expect(prefixedTag(['period:2026-12'], 'period:')).toBe('2026-12')
    expect(prefixedTag(['rating:5'], 'type')).toBe('')
    expect(prefixedTag(undefined, 'type')).toBe('')
  })
})
