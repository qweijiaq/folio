<script setup>
import { computed, ref, watch } from 'vue'
import Icon from './Icon.vue'
import ColoringCanvas from './ColoringCanvas.vue'
import { useModal } from '../composables/useModal'
import { api } from '../api/client'
import { toastError } from '../stores/toast'
import { mediaTypeConfig, iconpackPreviews, normalizeChapters, parseExtra, pickExif } from '../utils/media'
import { formatNumber, formatDuration, formatBytes } from '../utils/format'

// MediaLightbox 按资源类型渲染不同主体：图片/视频/音频/PDF/下载。
// Esc 关闭、左右方向键切换、焦点陷阱都走 useModal（与全站浮层同一套栈语义）。
const props = defineProps({
  items: { type: Array, default: () => [] },
  index: { type: Number, default: 0 },
  open: { type: Boolean, default: false }
})
const emit = defineEmits(['close', 'update:index'])

const container = ref(null)
const current = computed(() => props.items[props.index] || null)
const config = computed(() => mediaTypeConfig(current.value?.assetType))
const extra = computed(() => parseExtra(current.value?.extra))

useModal(() => props.open, {
  containerRef: container,
  onClose: () => emit('close')
})

function step(delta) {
  if (props.items.length < 2) return
  const next = (props.index + delta + props.items.length) % props.items.length
  emit('update:index', next)
}

function onKeydown(event) {
  if (!props.open) return
  if (event.key === 'ArrowLeft') {
    event.preventDefault()
    step(-1)
  } else if (event.key === 'ArrowRight') {
    event.preventDefault()
    step(1)
  }
}

watch(
  () => props.open,
  (open) => {
    if (typeof window === 'undefined') return
    if (open) window.addEventListener('keydown', onKeydown)
    else window.removeEventListener('keydown', onKeydown)
  }
)

// EXIF 展示字段：只显示用户手填的文字地点，绝不生成地图（合规）。
const exifRows = computed(() => {
  if (current.value?.assetType !== 'photo') return []
  const e = pickExif(current.value.extra)
  return [
    ['相机', e.camera], ['镜头', e.lens], ['焦距', e.focalLength],
    ['光圈', e.aperture], ['快门', e.shutter], ['ISO', e.iso],
    ['拍摄于', e.takenAt], ['地点', e.location]
  ].filter(([, v]) => v)
})

const chapters = computed(() => {
  if (current.value?.assetType !== 'video') return []
  return normalizeChapters(current.value.extra)
})

// 涂色页：默认看线稿，点击“开始涂色”切到画布模式。
const isColoring = computed(() => current.value?.assetType === 'coloring')
const coloringOpen = ref(false)
watch(
  () => [props.index, props.open],
  () => {
    coloringOpen.value = false
  }
)

// 图标包预览：SVG 一律以 <img> 加载，禁止内联解析。
const previews = computed(() => {
  if (current.value?.assetType !== 'iconpack') return []
  return iconpackPreviews(current.value.extra)
})

const videoEl = ref(null)
const gifStatic = ref(false)
function jumpTo(time) {
  if (videoEl.value) videoEl.value.currentTime = Number(time) || 0
  videoEl.value?.play?.()
}

// 下载：先 POST /api/media/:id/download 让服务端计数 +1 并拿回真实地址，
// 再保持「新窗口打开」的既有行为。计数失败不阻断下载——访客要的是文件。
const downloading = ref(false)
async function download(item) {
  if (!item || downloading.value) return
  downloading.value = true
  let href = item.fileURL
  try {
    const data = await api.mediaDownload(item.id)
    if (data?.fileURL) href = data.fileURL
    // 就地更新计数，无需重新拉列表。
    if (typeof data?.downloadCount === 'number') item.downloadCount = data.downloadCount
  } catch (err) {
    // 未登录/限流时静默回落到原地址：下载本身不该因为计数失败而不可用。
    if (err?.status && err.status !== 401 && err.status !== 429) toastError(err)
  } finally {
    downloading.value = false
  }
  if (href) window.open(href, '_blank', 'noopener,noreferrer')
}

// GIF 静态首帧切换：有 thumbURL 时复用为静态封面，否则提示需先补缩略图。
const isGif = computed(() => current.value?.assetType === 'gif')
const gifSrc = computed(() => (gifStatic.value && current.value?.thumbURL ? current.value.thumbURL : current.value?.fileURL))
watch(
  () => props.index,
  () => {
    gifStatic.value = false
  }
)
</script>

<template>
  <Transition name="lightbox-fade">
    <div v-if="open && current" class="media-lightbox" role="dialog" aria-modal="true" :aria-label="current.title" @click.self="emit('close')">
      <div ref="container" class="media-lightbox-panel" tabindex="-1">
        <button class="media-lightbox-close" type="button" aria-label="关闭" @click="emit('close')">
          <Icon name="close" :size="20" />
        </button>
        <button
          v-if="items.length > 1"
          class="media-lightbox-nav media-lightbox-nav--prev"
          type="button"
          aria-label="上一个"
          @click="step(-1)"
        >
          <Icon name="arrowLeft" :size="22" />
        </button>
        <button
          v-if="items.length > 1"
          class="media-lightbox-nav media-lightbox-nav--next"
          type="button"
          aria-label="下一个"
          @click="step(1)"
        >
          <Icon name="arrowRight" :size="22" />
        </button>

        <div class="media-lightbox-body">
          <!-- 图片 / 动图 / 摄影 -->
          <template v-if="config.lightbox === 'image'">
            <ColoringCanvas v-if="isColoring && coloringOpen" :src="current.fileURL" :extra="current.extra" />
            <img
              v-else
              :key="gifSrc"
              :src="isGif ? gifSrc : current.fileURL"
              :alt="current.title"
              class="media-lightbox-image"
            />
            <button
              v-if="isColoring && !coloringOpen"
              type="button"
              class="media-gif-toggle"
              @click="coloringOpen = true"
            >
              在线涂色
            </button>
            <button
              v-if="isGif && current.thumbURL"
              type="button"
              class="media-gif-toggle"
              @click="gifStatic = !gifStatic"
            >
              {{ gifStatic ? '播放动图' : '看静态封面' }}
            </button>
          </template>
          <!-- 视频 -->
          <video
            v-else-if="config.lightbox === 'video'"
            ref="videoEl"
            class="media-lightbox-video"
            :src="current.fileURL"
            :poster="current.thumbURL || undefined"
            controls
            preload="metadata"
          >
          </video>
          <!-- 音频 -->
          <div v-else-if="config.lightbox === 'audio'" class="media-lightbox-audio">
            <audio :src="current.fileURL" controls preload="metadata"></audio>
            <div v-if="extra.transcript" class="media-lightbox-transcript">
              <details>
                <summary>文字稿</summary>
                <pre class="media-lightbox-transcript-body">{{ extra.transcript }}</pre>
              </details>
            </div>
          </div>
          <!-- PDF（幻灯片/电子书）用原生 iframe，不引入 pdf.js -->
          <iframe
            v-else-if="config.lightbox === 'pdf'"
            class="media-lightbox-pdf"
            :src="current.fileURL"
            :title="current.title"
          ></iframe>
          <!-- 下载类：给出下载入口；图标包额外展示 SVG 预览网格 -->
          <div v-else class="media-lightbox-download">
            <div v-if="previews.length" class="media-iconpack-grid">
              <img
                v-for="(src, i) in previews"
                :key="i"
                :src="src"
                :alt="`${current.title} 预览 ${i + 1}`"
                loading="lazy"
              />
            </div>
            <template v-if="!previews.length">
              <Icon :name="config.icon" :size="48" />
              <p>点击下方按钮下载文件</p>
            </template>
            <button class="btn btn-primary btn-sm" type="button" :disabled="downloading" @click="download(current)">
              {{ downloading ? '准备下载…' : '下载整包' }}
            </button>
          </div>
        </div>

        <aside class="media-lightbox-side">
          <h2 class="media-lightbox-title">{{ current.title }}</h2>
          <p v-if="current.description" class="media-lightbox-desc">{{ current.description }}</p>
          <ul class="media-lightbox-meta">
            <li v-if="current.assetType === 'audio' || current.assetType === 'video'">
              <span>时长</span><span>{{ formatDuration(current.duration) }}</span>
            </li>
            <li v-if="current.pageCount"><span>页数</span><span>{{ current.pageCount }} 页</span></li>
            <li v-if="current.size"><span>大小</span><span>{{ formatBytes(current.size) }}</span></li>
            <li v-if="current.width && current.height">
              <span>尺寸</span><span>{{ current.width }}×{{ current.height }}</span>
            </li>
            <li v-if="current.downloadCount"><span>下载</span><span>{{ formatNumber(current.downloadCount) }} 次</span></li>
          </ul>

          <!-- EXIF（摄影集） -->
          <div v-if="exifRows.length" class="media-lightbox-exif">
            <h3>拍摄参数</h3>
            <dl>
              <template v-for="[label, value] in exifRows" :key="label">
                <dt>{{ label }}</dt>
                <dd>{{ value }}</dd>
              </template>
            </dl>
          </div>

          <!-- 章节（视频） -->
          <div v-if="chapters.length" class="media-lightbox-chapters">
            <h3>章节</h3>
            <button
              v-for="(ch, i) in chapters"
              :key="i"
              type="button"
              class="media-chapter"
              @click="jumpTo(ch.time)"
            >
              <span class="media-chapter-time">{{ formatDuration(ch.time) }}</span>
              <span>{{ ch.title }}</span>
            </button>
          </div>

          <div v-if="current.tags && current.tags.length" class="media-lightbox-tags">
            <span v-for="tag in current.tags" :key="tag" class="tag">{{ tag }}</span>
          </div>

          <button
            v-if="config.lightbox !== 'download'"
            class="media-lightbox-download-link"
            type="button"
            :disabled="downloading"
            @click="download(current)"
          >
            <Icon name="cloud" :size="14" /> {{ downloading ? '准备下载…' : '下载原文件' }}
          </button>
        </aside>
      </div>
    </div>
  </Transition>
</template>
