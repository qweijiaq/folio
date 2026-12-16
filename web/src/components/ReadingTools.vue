<script setup>
import { onBeforeUnmount, onMounted, ref } from 'vue'

// 阅读工具只保留两件事：字号与行宽。
// 专注/打印/栏位开合是「工具感」堆料，读者几乎不用，反而把正文页挤成仪表盘。
const SIZE_KEY = 'folio.reading.fontSize'
const WIDTH_KEY = 'folio.reading.width'
const sizes = [15, 17, 19, 21]
/* 三档与 markdown.css 的正文行宽同一把尺：标准 = 54rem（CSS 默认值），
   窄/宽各退进一档，改口径时两边一起改。 */
const widths = [
  { value: '46rem', label: '窄' },
  { value: '54rem', label: '标准' },
  { value: '60rem', label: '宽' }
]

// readNumber 从本地存储读取数值设置。
function readNumber(key, fallback) {
  try {
    const value = Number(localStorage.getItem(key))
    return Number.isFinite(value) && value > 0 ? value : fallback
  } catch {
    return fallback
  }
}

// readString 从本地存储读取字符串设置。
function readString(key, fallback) {
  try {
    return localStorage.getItem(key) || fallback
  } catch {
    return fallback
  }
}

const fontSize = ref(readNumber(SIZE_KEY, 17))
const savedWidth = readString(WIDTH_KEY, '54rem')
// 老版本存过 50rem：它在新的三档里已不是合法档，回落到标准档 54rem。
const width = ref(widths.some((item) => item.value === savedWidth) ? savedWidth : '54rem')

// apply 将阅读设置应用到页面并持久化。
function apply() {
  document.documentElement.style.setProperty('--reading-font-size', `${fontSize.value}px`)
  document.documentElement.style.setProperty('--reading-width', width.value)
  try {
    localStorage.setItem(SIZE_KEY, String(fontSize.value))
    localStorage.setItem(WIDTH_KEY, width.value)
  } catch {
    /* 隐私模式可能不可用 */
  }
}

// changeSize 调整正文字号。
function changeSize(delta) {
  const index = sizes.indexOf(fontSize.value)
  const next = Math.min(sizes.length - 1, Math.max(0, index + delta))
  fontSize.value = sizes[next]
  apply()
}

// cycleWidth 切换正文栏宽模式。
function cycleWidth() {
  const index = widths.findIndex((item) => item.value === width.value)
  width.value = widths[(index + 1) % widths.length].value
  apply()
}

onMounted(apply)

onBeforeUnmount(() => {
  document.documentElement.style.removeProperty('--reading-font-size')
  document.documentElement.style.removeProperty('--reading-width')
})
</script>

<template>
  <div class="reading-tools" role="toolbar" aria-label="阅读设置">
    <button type="button" :disabled="fontSize <= sizes[0]" aria-label="减小字号" title="减小字号" @click="changeSize(-1)">A−</button>
    <span class="reading-tools-size" :key="fontSize" aria-live="polite">{{ fontSize }}</span>
    <button type="button" :disabled="fontSize >= sizes[sizes.length - 1]" aria-label="增大字号" title="增大字号" @click="changeSize(1)">A+</button>
    <button type="button" :title="`阅读宽度：${widths.find((item) => item.value === width)?.label}`" @click="cycleWidth">
      <span class="reading-tools-width" :key="width">行宽 · {{ widths.find((item) => item.value === width)?.label }}</span>
    </button>
  </div>
</template>
