<script setup>
import { onBeforeUnmount, ref } from 'vue'
import { floodFill, parseHexColor } from '../utils/floodfill'
import { parseExtra } from '../utils/media'

// 涂色页：把线稿画到 <canvas> 上，点击封闭区域用 flood fill 填色，
// “下载我的涂色”用 toDataURL 导出 PNG。线稿必须与页面同源（本地存储）；
// 七牛等跨域存储需配置 CORS，否则 getImageData 会抛安全错误——这里降级为提示。
const props = defineProps({
  src: { type: String, required: true },
  extra: { type: String, default: '' }
})

const DEFAULT_PALETTE = ['#2f4f9e', '#a64232', '#3f6b57', '#c98a2b', '#6b4f9e', '#1e1e1a']
const palette = (() => {
  const arr = parseExtra(props.extra).palette
  if (Array.isArray(arr)) {
    const valid = arr.map(parseHexColor).filter(Boolean)
    if (valid.length) return valid.map((c) => `#${toHex(c)}`)
  }
  return DEFAULT_PALETTE
})()

function toHex({ r, g, b }) {
  return [r, g, b].map((v) => v.toString(16).padStart(2, '0')).join('')
}

const canvas = ref(null)
const color = ref(palette[0])
const status = ref('')
const ready = ref(false)
const failed = ref(false)
const hasEdits = ref(false)

function loadImage() {
  const img = new Image()
  img.crossOrigin = 'anonymous'
  img.onload = () => {
    const cv = canvas.value
    if (!cv) return
    cv.width = img.naturalWidth || 800
    cv.height = img.naturalHeight || 600
    const ctx = cv.getContext('2d', { willReadFrequently: true })
    ctx.drawImage(img, 0, 0)
    // 测试能否读取像素（跨域会抛错）
    try {
      ctx.getImageData(0, 0, 1, 1)
      ready.value = true
    } catch {
      failed.value = true
      status.value = '线稿来自跨域存储，浏览器禁止涂色。请下载后本地涂色。'
    }
  }
  img.onerror = () => {
    failed.value = true
    status.value = '线稿加载失败。'
  }
  img.src = props.src
}

function onCanvasClick(event) {
  const cv = canvas.value
  if (!cv || !ready.value) return
  const rect = cv.getBoundingClientRect()
  const x = ((event.clientX - rect.left) / rect.width) * cv.width
  const y = ((event.clientY - rect.top) / rect.height) * cv.height
  const ctx = cv.getContext('2d', { willReadFrequently: true })
  const imageData = ctx.getImageData(0, 0, cv.width, cv.height)
  const fill = parseHexColor(color.value)
  const filled = floodFill(imageData, x, y, fill, 32)
  if (filled > 0) {
    ctx.putImageData(imageData, 0, 0)
    hasEdits.value = true
    status.value = ''
  } else {
    status.value = '这里没有可填充的封闭区域（开放区域或已填同色）。'
  }
}

function exportPng() {
  const cv = canvas.value
  if (!cv) return
  try {
    const url = cv.toDataURL('image/png')
    const a = document.createElement('a')
    a.href = url
    a.download = '我的涂色.png'
    a.click()
  } catch {
    status.value = '导出失败（可能受跨域限制）。'
  }
}

loadImage()
// 组件卸载时无定时器/监听需要清理；canvas 引用由 Vue 回收。
onBeforeUnmount(() => {
  ready.value = false
})
</script>

<template>
  <div class="coloring-canvas">
    <div class="coloring-toolbar" role="toolbar" aria-label="涂色工具">
      <span class="coloring-label">颜色</span>
      <button
        v-for="c in palette"
        :key="c"
        type="button"
        class="coloring-swatch"
        :class="{ 'is-active': color === c }"
        :style="{ background: c }"
        :aria-label="`选择颜色 ${c}`"
        :aria-pressed="color === c"
        @click="color = c"
      ></button>
      <button type="button" class="btn btn-sm" :disabled="!hasEdits" @click="exportPng">下载我的涂色</button>
    </div>
    <div class="coloring-stage">
      <canvas ref="canvas" class="coloring-canvas-el" @click="onCanvasClick"></canvas>
    </div>
    <p v-if="status" class="coloring-status" role="status">{{ status }}</p>
  </div>
</template>
