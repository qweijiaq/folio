// 媒体资源类型 → 展示配置映射。B0 基座只放通用配置；各类型专属视图
// （瀑布流、相册、章节、涂色等）在各自任务里扩展 MEDIA_TYPES 的字段。
//
// 所有 13 类 asset_type 必须在此有且仅有一份配置，MediaGallery/MediaLightbox
// 以及 /media 分类页都只从这里取展示参数，避免各页各写一套尺寸/角标。

// 每种类型的展示配置：
// - label：中文名（导航、标题、空状态都用它）
// - icon：复用 Icon.vue 的图标名
// - layout：卡片布局 —— masonry(瀑布流) / grid(等宽网格) / wide(宽幅) / list(列表)
// - aspect：卡片封面宽高比（CSS aspect-ratio 值，masonry 下为 0 表示按原图）
// - badge：卡片角标文案（可空）
// - lightbox：灯箱主内容渲染方式 —— image / video / audio / pdf / download
// - showDuration：卡片是否显示时长
// - showResolution：卡片是否显示分辨率
// - album：是否按 extra.album 分组（摄影集）
// - ratioFilter：是否显示宽高比筛选条（壁纸）
// - noAutoplay：灯箱内是否禁用自动行为（GIF 在 reduced-motion 下用首帧）
export const MEDIA_TYPES = {
  image: { label: '图片作品集', icon: 'image', layout: 'masonry', aspect: 0, badge: '', lightbox: 'image', showDuration: false, showResolution: false, album: false, ratioFilter: false },
  photo: { label: '摄影集', icon: 'image', layout: 'masonry', aspect: 0, badge: '摄影', lightbox: 'image', showDuration: false, showResolution: true, album: true, ratioFilter: false },
  gif: { label: '动图', icon: 'image', layout: 'grid', aspect: 1, badge: '动图', lightbox: 'image', showDuration: false, showResolution: false, album: false, ratioFilter: false },
  infographic: { label: '信息图', icon: 'chart', layout: 'wide', aspect: 16 / 9, badge: '信息图', lightbox: 'image', showDuration: false, showResolution: false, album: false, ratioFilter: false },
  wallpaper: { label: '壁纸', icon: 'image', layout: 'grid', aspect: 16 / 9, badge: '', lightbox: 'image', showDuration: false, showResolution: true, album: false, ratioFilter: true },
  iconpack: { label: '图标素材包', icon: 'layers', layout: 'grid', aspect: 1, badge: '素材包', lightbox: 'download', showDuration: false, showResolution: false, album: false, ratioFilter: false },
  sticker: { label: '表情包', icon: 'feather', layout: 'grid', aspect: 1, badge: '表情', lightbox: 'image', showDuration: false, showResolution: false, album: false, ratioFilter: false },
  coloring: { label: '涂色页', icon: 'edit', layout: 'grid', aspect: 1, badge: '涂色', lightbox: 'image', showDuration: false, showResolution: false, album: false, ratioFilter: false },
  video: { label: '视频', icon: 'terminal', layout: 'wide', aspect: 16 / 9, badge: '视频', lightbox: 'video', showDuration: true, showResolution: false, album: false, ratioFilter: false },
  audio: { label: '音频播客', icon: 'message', layout: 'list', aspect: 0, badge: '音频', lightbox: 'audio', showDuration: true, showResolution: false, album: false, ratioFilter: false },
  slides: { label: '幻灯片', icon: 'layers', layout: 'grid', aspect: 4 / 3, badge: 'Slides', lightbox: 'pdf', showDuration: false, showResolution: false, album: false, ratioFilter: false },
  ebook: { label: '电子书', icon: 'book', layout: 'grid', aspect: 3 / 4, badge: '电子书', lightbox: 'pdf', showDuration: false, showResolution: false, album: false, ratioFilter: false },
  download: { label: '资源下载', icon: 'cloud', layout: 'list', aspect: 0, badge: '下载', lightbox: 'download', showDuration: false, showResolution: false, album: false, ratioFilter: false }
}

// ASSET_TYPE_ORDER 是 /media 聚合页与筛选条的固定顺序。
export const ASSET_TYPE_ORDER = [
  'image', 'photo', 'gif', 'infographic', 'wallpaper',
  'video', 'audio', 'slides', 'ebook',
  'iconpack', 'sticker', 'coloring', 'download'
]

// mediaTypeConfig 取某类型的配置；未知类型回落到 image 的基础配置，
// 保证组件永远拿到完整字段而不是 undefined。
export function mediaTypeConfig(type) {
  return MEDIA_TYPES[type] || MEDIA_TYPES.image
}

// isValidAssetType 与后端 models.IsAssetType 对齐。
export function isValidAssetType(type) {
  return Object.prototype.hasOwnProperty.call(MEDIA_TYPES, type)
}

// parseExtra 把后端返回的 extra（JSON 字符串）安全解析成对象；
// 非法或空串返回 {}，绝不抛错。
export function parseExtra(raw) {
  if (!raw) return {}
  if (Array.isArray(raw)) return {}
  if (typeof raw === 'object') return raw
  try {
    const parsed = JSON.parse(raw)
    return parsed && typeof parsed === 'object' && !Array.isArray(parsed) ? parsed : {}
  } catch {
    return {}
  }
}

// ratingFromTags 解析 tags 中的 rating:1..5，无效值（0/6/非整数/缺失）返回 0 表示不渲染星级。
export function ratingFromTags(tags) {
  if (!Array.isArray(tags)) return 0
  for (const t of tags) {
    if (typeof t === 'string' && t.startsWith('rating:')) {
      const n = Number(t.slice('rating:'.length))
      return Number.isInteger(n) && n >= 1 && n <= 5 ? n : 0
    }
  }
  return 0
}

// prefixedTag 取 tags 中形如 prefix:value 的值，无则空串（reading 的 type、report 的 period 共用）。
export function prefixedTag(tags, prefix) {
  if (!Array.isArray(tags)) return ''
  const head = prefix.endsWith(':') ? prefix : `${prefix}:`
  for (const t of tags) {
    if (typeof t === 'string' && t.startsWith(head)) return t.slice(head.length)
  }
  return ''
}

// WALLPAPER_RATIOS 是壁纸筛选条内置的常见比例。value 用于比较，label 用于展示。
export const WALLPAPER_RATIOS = [
  { key: '16:9', value: 16 / 9, label: '16:9' },
  { key: '16:10', value: 16 / 10, label: '16:10' },
  { key: '4:3', value: 4 / 3, label: '4:3' },
  { key: '1:1', value: 1, label: '1:1' },
  { key: '9:19.5', value: 9 / 19.5, label: '手机 9:19.5' }
]

// RATIO_TOLERANCE 是宽高比浮点比较的容差：0.02 足以覆盖常见分辨率的小数误差，
// 又不至于把 16:10(1.6) 和 16:9(1.78) 判成同一类。
export const RATIO_TOLERANCE = 0.02

// matchRatio 判断宽高是否落在某个目标比例容差内；无效尺寸返回 false。
export function matchRatio(width, height, target, tolerance = RATIO_TOLERANCE) {
  const w = Number(width)
  const h = Number(height)
  if (!w || !h || w <= 0 || h <= 0) return false
  return Math.abs(w / h - target) <= tolerance
}

// ratioKeyOf 返回某宽高最接近的内置比例 key，无匹配返回空串（用于卡片角标/筛选）。
export function ratioKeyOf(width, height) {
  const w = Number(width)
  const h = Number(height)
  if (!w || !h || w <= 0 || h <= 0) return ''
  const actual = w / h
  let best = ''
  let bestDiff = Infinity
  for (const r of WALLPAPER_RATIOS) {
    const diff = Math.abs(actual - r.value)
    if (diff <= RATIO_TOLERANCE && diff < bestDiff) {
      bestDiff = diff
      best = r.key
    }
  }
  return best
}

// groupPhotosByAlbum 把摄影集条目按 extra.album 分组，无相册的归入“未分册”。
// 返回 [{ album, items }]，分组顺序按首次出现，保持服务端排序。
export function groupPhotosByAlbum(items) {
  const order = []
  const map = new Map()
  for (const item of items || []) {
    const album = String(parseExtra(item.extra).album || '').trim() || '未分册'
    if (!map.has(album)) {
      map.set(album, [])
      order.push(album)
    }
    map.get(album).push(item)
  }
  return order.map((album) => ({ album, items: map.get(album) }))
}

// EXIF_FIELDS 是摄影集灯箱允许展示的 EXIF 字段白名单（与后端 media.go 的 extra 校验对齐）。
// location 只存文字地点名，绝不存经纬度、不生成地图。
export const EXIF_FIELDS = ['camera', 'lens', 'focalLength', 'aperture', 'shutter', 'iso', 'takenAt', 'location', 'album']

// pickExif 从 extra 中挑出白名单内的非空字符串字段，非法类型一律剔除。
export function pickExif(extra) {
  const src = parseExtra(extra)
  const out = {}
  for (const key of EXIF_FIELDS) {
    const v = src[key]
    if (typeof v === 'string' && v.trim()) out[key] = v.trim()
  }
  return out
}

// normalizeChapters 把 extra.chapters 清洗成 [{time:number(秒), title:string}]，
// 丢弃 time 非有限数、title 空或非法的条目；无有效条目返回 []。
export function normalizeChapters(extra) {
  const raw = parseExtra(extra).chapters
  if (!Array.isArray(raw)) return []
  const out = []
  for (const ch of raw) {
    if (!ch || typeof ch !== 'object') continue
    const time = Number(ch.time)
    const title = typeof ch.title === 'string' ? ch.title.trim() : ''
    if (!Number.isFinite(time) || time < 0 || !title) continue
    out.push({ time, title })
  }
  return out
}

// downloadMeta 生成下载类卡片的信息行：版本 · 大小 · 下载次数（缺省项自动省略）。
export function downloadMeta(item, formatBytes) {
  const parts = []
  const version = parseExtra(item?.extra).version
  if (typeof version === 'string' && version.trim()) parts.push(version.trim())
  if (item?.size > 0 && typeof formatBytes === 'function') parts.push(formatBytes(item.size))
  if (item?.downloadCount > 0) parts.push(`下载 ${item.downloadCount} 次`)
  return parts
}

// iconpackPreviews 取图标包 extra.preview（字符串 URL 数组），过滤非字符串/空值。
// SVG 预览必须以 <img> 加载，绝不内联解析（XSS）。
export function iconpackPreviews(extra) {
  const raw = parseExtra(extra).preview
  if (!Array.isArray(raw)) return []
  return raw.filter((u) => typeof u === 'string' && u.trim()).map((u) => u.trim())
}

// stickerMoods 收集表情包的 tags 作为情绪标签（去重，保持出现顺序）。
export function stickerMoods(items) {
  const seen = new Set()
  const out = []
  for (const item of items || []) {
    for (const tag of item.tags || []) {
      if (typeof tag === 'string' && tag && !seen.has(tag)) {
        seen.add(tag)
        out.push(tag)
      }
    }
  }
  return out
}

// filterByMood 按情绪标签过滤表情包；mood 为空返回全部。
export function filterByMood(items, mood) {
  if (!mood) return items || []
  return (items || []).filter((item) => (item.tags || []).includes(mood))
}
