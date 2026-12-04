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
export const MEDIA_TYPES = {
  image: { label: '图片作品集', icon: 'image', layout: 'masonry', aspect: 0, badge: '', lightbox: 'image', showDuration: false, showResolution: false },
  photo: { label: '摄影集', icon: 'image', layout: 'masonry', aspect: 0, badge: '摄影', lightbox: 'image', showDuration: false, showResolution: true },
  gif: { label: '动图', icon: 'image', layout: 'grid', aspect: 1, badge: '动图', lightbox: 'image', showDuration: false, showResolution: false },
  infographic: { label: '信息图', icon: 'chart', layout: 'wide', aspect: 16 / 9, badge: '信息图', lightbox: 'image', showDuration: false, showResolution: false },
  wallpaper: { label: '壁纸', icon: 'image', layout: 'grid', aspect: 16 / 9, badge: '', lightbox: 'image', showDuration: false, showResolution: true },
  iconpack: { label: '图标素材包', icon: 'layers', layout: 'grid', aspect: 1, badge: '素材包', lightbox: 'download', showDuration: false, showResolution: false },
  sticker: { label: '表情包', icon: 'feather', layout: 'grid', aspect: 1, badge: '表情', lightbox: 'image', showDuration: false, showResolution: false },
  coloring: { label: '涂色页', icon: 'edit', layout: 'grid', aspect: 1, badge: '涂色', lightbox: 'image', showDuration: false, showResolution: false },
  video: { label: '视频', icon: 'terminal', layout: 'wide', aspect: 16 / 9, badge: '视频', lightbox: 'video', showDuration: true, showResolution: false },
  audio: { label: '音频播客', icon: 'message', layout: 'list', aspect: 0, badge: '音频', lightbox: 'audio', showDuration: true, showResolution: false },
  slides: { label: '幻灯片', icon: 'layers', layout: 'grid', aspect: 4 / 3, badge: 'Slides', lightbox: 'pdf', showDuration: false, showResolution: false },
  ebook: { label: '电子书', icon: 'book', layout: 'grid', aspect: 3 / 4, badge: '电子书', lightbox: 'pdf', showDuration: false, showResolution: false },
  download: { label: '资源下载', icon: 'cloud', layout: 'list', aspect: 0, badge: '下载', lightbox: 'download', showDuration: false, showResolution: false }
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
