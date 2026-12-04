import { describe, expect, it } from 'vitest'
import {
  ASSET_TYPE_ORDER,
  MEDIA_TYPES,
  RATIO_TOLERANCE,
  WALLPAPER_RATIOS,
  downloadMeta,
  filterByMood,
  groupPhotosByAlbum,
  iconpackPreviews,
  isValidAssetType,
  matchRatio,
  mediaTypeConfig,
  normalizeChapters,
  parseExtra,
  pickExif,
  prefixedTag,
  ratingFromTags,
  ratioKeyOf,
  stickerMoods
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

describe('wallpaper ratio', () => {
  it('matchRatio 用容差比较，边界不外溢', () => {
    expect(matchRatio(1920, 1080, 16 / 9)).toBe(true)
    expect(matchRatio(2560, 1600, 16 / 10)).toBe(true)
    expect(matchRatio(1080, 2340, 9 / 19.5)).toBe(true)
    // 16:10(1.6) 不应被判成 16:9(1.78)
    expect(matchRatio(2560, 1600, 16 / 9)).toBe(false)
    // 无效尺寸
    expect(matchRatio(0, 1080, 16 / 9)).toBe(false)
    expect(matchRatio(1920, 0, 16 / 9)).toBe(false)
    // 容差边界：恰好在容差内的比例应通过
    const near = WALLPAPER_RATIOS[0].value + RATIO_TOLERANCE / 2
    expect(matchRatio(near * 100, 100, WALLPAPER_RATIOS[0].value)).toBe(true)
  })

  it('ratioKeyOf 返回最接近的内置比例 key', () => {
    expect(ratioKeyOf(1920, 1080)).toBe('16:9')
    expect(ratioKeyOf(2560, 1600)).toBe('16:10')
    expect(ratioKeyOf(1000, 1000)).toBe('1:1')
    expect(ratioKeyOf(3, 5)).toBe('') // 无匹配
    expect(ratioKeyOf(0, 0)).toBe('')
  })
})

describe('groupPhotosByAlbum', () => {
  it('按 extra.album 分组，无相册归入“未分册”，保持首次出现顺序', () => {
    const items = [
      { id: 1, extra: '{"album":"杭州"}' },
      { id: 2, extra: '{"album":"苏州"}' },
      { id: 3, extra: '{"album":"杭州"}' },
      { id: 4, extra: '' }
    ]
    const groups = groupPhotosByAlbum(items)
    expect(groups.map((g) => g.album)).toEqual(['杭州', '苏州', '未分册'])
    expect(groups[0].items.map((i) => i.id)).toEqual([1, 3])
    expect(groups[2].items.map((i) => i.id)).toEqual([4])
  })

  it('空输入返回空数组', () => {
    expect(groupPhotosByAlbum([])).toEqual([])
    expect(groupPhotosByAlbum(undefined)).toEqual([])
  })
})

describe('pickExif', () => {
  it('只保留白名单内的非空字符串字段，剔除非法类型', () => {
    const extra = JSON.stringify({
      camera: 'X100V',
      iso: 400, // 非字符串 → 剔除
      location: ' 杭州·西湖 ',
      gps: '30.2,120.1', // 不在白名单
      lens: ''
    })
    expect(pickExif(extra)).toEqual({ camera: 'X100V', location: '杭州·西湖' })
  })

  it('非法 extra 返回空对象', () => {
    expect(pickExif('')).toEqual({})
    expect(pickExif('{bad')).toEqual({})
  })
})

describe('normalizeChapters', () => {
  it('清洗章节数组，丢弃非法 time/title', () => {
    const extra = JSON.stringify({
      chapters: [
        { time: 0, title: '开场' },
        { time: 65, title: ' 第二节 ' },
        { time: -1, title: '负时间' },
        { time: 'abc', title: '坏时间' },
        { time: 10, title: '' },
        'garbage'
      ]
    })
    expect(normalizeChapters(extra)).toEqual([
      { time: 0, title: '开场' },
      { time: 65, title: '第二节' }
    ])
  })

  it('无 chapters 或非法 extra 返回空数组', () => {
    expect(normalizeChapters('')).toEqual([])
    expect(normalizeChapters('{"chapters":5}')).toEqual([])
    expect(normalizeChapters('{bad')).toEqual([])
  })
})

describe('downloadMeta', () => {
  const fmt = (b) => `${Math.round(b / 1024)}KB`
  it('按 版本 · 大小 · 下载次数 组合，缺省项省略', () => {
    expect(downloadMeta({ extra: '{"version":"v1.2"}', size: 2048, downloadCount: 128 }, fmt)).toEqual(['v1.2', '2KB', '下载 128 次'])
    expect(downloadMeta({ extra: '', size: 1024, downloadCount: 0 }, fmt)).toEqual(['1KB'])
    expect(downloadMeta({}, fmt)).toEqual([])
  })
})

describe('iconpack & sticker helpers', () => {
  it('iconpackPreviews 只取字符串 URL', () => {
    expect(iconpackPreviews('{"preview":["/a.svg","  ","/b.svg",5]}')).toEqual(['/a.svg', '/b.svg'])
    expect(iconpackPreviews('')).toEqual([])
    expect(iconpackPreviews('{"preview":"notarray"}')).toEqual([])
  })

  it('stickerMoods 收集去重情绪标签，filterByMood 过滤', () => {
    const items = [
      { tags: ['开心', '摸鱼'] },
      { tags: ['摸鱼', '崩溃'] },
      { tags: [] }
    ]
    expect(stickerMoods(items)).toEqual(['开心', '摸鱼', '崩溃'])
    expect(filterByMood(items, '摸鱼').length).toBe(2)
    expect(filterByMood(items, '崩溃').length).toBe(1)
    expect(filterByMood(items, '').length).toBe(3)
  })
})
