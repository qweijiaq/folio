<script setup>
import { onBeforeUnmount, onMounted, ref } from 'vue'

// 阅读工具只保留两件事：字号与行宽。
// 专注/打印/栏位开合是「工具感」堆料，读者几乎不用，反而把正文页挤成仪表盘。
const SIZE_KEY = 'folio.reading.fontSize'
const WIDTH_KEY = 'folio.reading.width'
const sizes = [15, 17, 19, 21]
// 存储键沿用原先的三档，实际排版由全站阅读列的设计变量控制。
const widths = [
  { value: '46rem', measure: 'var(--reader-narrow)', label: '窄' },
  { value: '54rem', measure: 'var(--reader-standard)', label: '标准' },
  { value: '60rem', measure: 'var(--reader-wide)', label: '宽' }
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

const savedSize = readNumber(SIZE_KEY, 17)
const fontSize = ref(sizes.includes(savedSize) ? savedSize : 17)
const savedWidth = readString(WIDTH_KEY, '54rem')
// 早期版本记录的未知档位回落到标准行宽。
const width = ref(widths.some((item) => item.value === savedWidth) ? savedWidth : '54rem')

// apply 将阅读设置应用到页面并持久化。
function apply() {
  document.documentElement.style.setProperty('--reading-font-size', `${fontSize.value}px`)
  document.documentElement.style.setProperty('--reading-width', widths.find(item => item.value === width.value).measure)
  try {
    localStorage.setItem(SIZE_KEY, String(fontSize.value))
    localStorage.setItem(WIDTH_KEY, width.value)
  } catch {
    /* 隐私模式可能不可用 */
  }
}

// 排版变化时保留靠近视口上方的段落及段内位置，首页题头仍在视野中时保持原位。
function applyInPlace() {
  const prose = document.querySelector('.prose-sheet > .prose')
  const line = Math.min(160, window.innerHeight / 3)
  const rect = prose?.getBoundingClientRect()
  if (!rect || rect.top >= line || rect.bottom <= line) return apply()
  const block = Array.from(prose.children).find(el => el.getBoundingClientRect().bottom >= line)
  if (!block) return apply()
  const before = block.getBoundingClientRect()
  const offset = Math.max(0, line - before.top) / (before.height || 1)
  apply()
  const after = block.getBoundingClientRect()
  const delta = after.top - before.top + offset * (after.height - before.height)
  if (Math.abs(delta) >= 1) window.scrollBy({ top: delta, behavior: 'instant' })
}

// changeSize 调整正文字号。
function changeSize(delta) {
  const index = sizes.indexOf(fontSize.value)
  const next = Math.min(sizes.length - 1, Math.max(0, index + delta))
  fontSize.value = sizes[next]
  applyInPlace()
}

// cycleWidth 切换正文栏宽模式。
function cycleWidth() {
  const index = widths.findIndex((item) => item.value === width.value)
  width.value = widths[(index + 1) % widths.length].value
  applyInPlace()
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
