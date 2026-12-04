<script setup>
import { computed } from 'vue'
import Icon from './Icon.vue'
import { groupPhotosByAlbum, mediaTypeConfig, downloadMeta, parseExtra } from '../utils/media'
import { formatNumber, formatDuration, formatBytes } from '../utils/format'

// MediaGallery 是基座的统一卡片网格：按 type 从 media.js 取布局配置，
// 渲染瀑布流 / 等宽网格 / 宽幅 / 列表四种形态。点击卡片触发 open(index)。
// 摄影集（album=true）额外按 extra.album 分节；GIF 在 reduced-motion 下用静态首帧。
const props = defineProps({
  items: { type: Array, default: () => [] },
  type: { type: String, default: '' },
  showDescription: { type: Boolean, default: true }
})
const emit = defineEmits(['open'])

const preferStatic = typeof window !== 'undefined' && window.matchMedia
  ? window.matchMedia('(prefers-reduced-motion: reduce)').matches
  : false

const activeConfig = computed(() => mediaTypeConfig(props.type || props.items[0]?.assetType || 'image'))

const layout = computed(() => {
  if (props.type) return mediaTypeConfig(props.type).layout
  const first = props.items[0]
  if (!first) return 'grid'
  const types = new Set(props.items.map((i) => i.assetType))
  return types.size === 1 ? mediaTypeConfig(first.assetType).layout : 'grid'
})

// 分组渲染：album=true 时按相册分节，否则单组（组名空）。
// 每个条目携带原始 index，点击时回传给灯箱定位。
const groups = computed(() => {
  const indexed = props.items.map((item, index) => ({ item, index, config: mediaTypeConfig(props.type || item.assetType) }))
  if (activeConfig.value.album && props.items.length) {
    const albums = groupPhotosByAlbum(props.items)
    const byId = new Map(props.items.map((item, index) => [item.id, index]))
    return albums.map((g) => ({
      album: g.album,
      entries: g.items.map((item) => ({ item, index: byId.get(item.id), config: mediaTypeConfig(item.assetType) }))
    }))
  }
  return [{ album: '', entries: indexed }]
})

function thumbSrc(item, config) {
  if (item.thumbURL) return item.thumbURL
  // GIF 在 reduced-motion 下优先静态首帧（thumbURL），无缩略图时退回原图。
  if (config.badge === '动图' && preferStatic && item.thumbURL) return item.thumbURL
  return item.fileURL
}

function resolutionText(item) {
  if (!item.width || !item.height) return ''
  return `${item.width}×${item.height}`
}

function stars(extra) {
  const raw = parseExtra(extra).rating
  const n = Number(raw)
  if (!Number.isInteger(n) || n < 1 || n > 5) return 0
  return n
}
</script>

<template>
  <div class="media-gallery-wrap">
    <section v-for="group in groups" :key="group.album || 'all'" class="media-album">
      <h2 v-if="group.album" class="media-album-title">{{ group.album }}</h2>
      <div class="media-gallery" :class="`media-gallery--${layout}`">
        <button
          v-for="entry in group.entries"
          :key="entry.item.id"
          type="button"
          class="media-card"
          :class="`media-card--${entry.config.layout}`"
          :aria-label="`查看 ${entry.item.title}`"
          @click="emit('open', entry.index)"
        >
          <span class="media-card-thumb">
            <img
              v-if="entry.config.lightbox === 'image' || entry.item.thumbURL"
              :src="thumbSrc(entry.item, entry.config)"
              :alt="entry.item.title"
              loading="lazy"
              decoding="async"
            />
            <span v-else class="media-card-placeholder" aria-hidden="true">
              <Icon :name="entry.config.icon" :size="28" />
            </span>
            <span v-if="entry.config.badge" class="media-card-badge">{{ entry.config.badge }}</span>
            <span v-if="entry.config.showDuration && entry.item.duration" class="media-card-duration">{{ formatDuration(entry.item.duration) }}</span>
          </span>
          <span class="media-card-body">
            <span class="media-card-title">{{ entry.item.title }}</span>
            <span v-if="showDescription && entry.item.description" class="media-card-desc">{{ entry.item.description }}</span>
            <span class="media-card-meta">
              <span v-if="entry.config.showResolution && resolutionText(entry.item)">{{ resolutionText(entry.item) }}</span>
              <span v-if="entry.config.lightbox === 'download' && downloadMeta(entry.item, formatBytes).length" class="media-card-download-meta">
                {{ downloadMeta(entry.item, formatBytes).join(' · ') }}
              </span>
              <span v-if="stars(entry.item.extra)" class="media-card-stars" :aria-label="`评分 ${stars(entry.item.extra)} 星`">
                <Icon v-for="n in stars(entry.item.extra)" :key="n" name="star" :size="12" />
              </span>
              <span v-if="entry.item.downloadCount && entry.config.lightbox !== 'download'" class="media-card-downloads">{{ formatNumber(entry.item.downloadCount) }} 次下载</span>
            </span>
          </span>
        </button>
      </div>
    </section>
  </div>
</template>
