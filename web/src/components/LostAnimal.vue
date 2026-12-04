<script setup>
import { getCurrentInstance, nextTick, onMounted, watch } from 'vue'
import { ui } from '../stores/ui'
import { drawLostAnimal } from '../utils/sketch'

// 手绘迷路动物：rough.js 画一只歪猫 + 问号。主题切换时重绘（读 CSS 变量取色）。
// prefers-reduced-motion 下不加入场摆动，只保留静止画面。
const instance = getCurrentInstance()
const motion = typeof window !== 'undefined' && window.matchMedia
  ? window.matchMedia('(prefers-reduced-motion: reduce)')
  : null

function render() {
  const tree = instance?.subTree
  const wrapper = tree && tree.el && tree.el.nodeType === 1 ? tree.el : null
  if (!wrapper) return
  let svg = wrapper.querySelector('svg')
  if (!svg) {
    svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg')
    svg.setAttribute('viewBox', '0 0 120 120')
    svg.setAttribute('role', 'img')
    svg.setAttribute('aria-label', '一只歪着头的小猫，头顶冒出一个问号')
    wrapper.appendChild(svg)
  }
  drawLostAnimal(svg)
}

onMounted(() => nextTick(render))
watch(
  () => ui.theme,
  () => nextTick(render)
)
</script>

<template>
  <span class="lost-animal" :class="{ 'is-still': motion && motion.matches }" aria-hidden="false"></span>
</template>
