<script setup>
import { computed } from 'vue'
import Icon from './Icon.vue'
import { mediaTypeConfig, parseExtra } from '../utils/media'
import { formatNumber, formatDuration } from '../utils/format'

// MediaGallery 是 B0 基座的统一卡片网格：按 type 从 media.js 取布局配置，
// 渲染瀑布流 / 等宽网格 / 宽幅 / 列表四种形态。点击卡片触发 open(index)。
// 各类型专属视图（相册分组、章节、涂色）在各自任务里包一层，不重复实现卡片。
const props = defineProps({
  items: { type: Array, default: () => [] },
  // 覆盖类型（例如相册页强制 photo 布局）；不给则逐项取 item.assetType。
  type: { type: String, default: '' },
  // 列表卡片是否展示描述
  showDescription: { type: Boolean, default: true }
})
const emit = defineEmits(['open'])

const configs = computed(() =>
  props.items.map((item) => mediaTypeConfig(props.type || item.assetType))
)

// 整体布局：以覆盖类型为准，否则取首项类型配置；混合列表回落到 grid。
const layout = computed(() => {
  if (props.type) return mediaTypeConfig(props.type).layout
  const first = props.items[0]
  if (!first) return 'grid'
  const types = new Set(props.items.map((i) => i.assetType))
  return types.size === 1 ? mediaTypeConfig(first.assetType).layout : 'grid'
})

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
  <div class="media-gallery" :class="`media-gallery--${layout}`">
    <button
      v-for="(item, index) in items"
      :key="item.id"
      type="button"
      class="media-card"
      :class="`media-card--${configs[index].layout}`"
      :aria-label="`查看 ${item.title}`"
      @click="emit('open', index)"
    >
      <span class="media-card-thumb">
        <img
          v-if="item.thumbURL || configs[index].lightbox === 'image'"
          :src="item.thumbURL || item.fileURL"
          :alt="item.title"
          loading="lazy"
          decoding="async"
        />
        <span v-else class="media-card-placeholder" aria-hidden="true">
          <Icon :name="configs[index].icon" :size="28" />
        </span>
        <span v-if="configs[index].badge" class="media-card-badge">{{ configs[index].badge }}</span>
        <span v-if="configs[index].showDuration && item.duration" class="media-card-duration">{{ formatDuration(item.duration) }}</span>
      </span>
      <span class="media-card-body">
        <span class="media-card-title">{{ item.title }}</span>
        <span v-if="showDescription && item.description" class="media-card-desc">{{ item.description }}</span>
        <span class="media-card-meta">
          <span v-if="configs[index].showResolution && resolutionText(item)">{{ resolutionText(item) }}</span>
          <span v-if="stars(item.extra)" class="media-card-stars" :aria-label="`评分 ${stars(item.extra)} 星`">
            <Icon v-for="n in stars(item.extra)" :key="n" name="star" :size="12" />
          </span>
          <span v-if="item.downloadCount" class="media-card-downloads">{{ formatNumber(item.downloadCount) }} 次下载</span>
        </span>
      </span>
    </button>
  </div>
</template>
