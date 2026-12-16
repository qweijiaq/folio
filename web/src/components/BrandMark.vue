<script setup>
import { getCurrentInstance, nextTick, onMounted, watch } from 'vue'
import { ui } from '../stores/ui'
import { drawBrandMark } from '../utils/sketch'

// animate：首页 header 的标志首次入场时一笔一笔描出来（≤800ms）。
// 模块级 played 标记保证整次会话只播一次，切走再回不重播；
// prefers-reduced-motion 下直接显示完成态。
const props = defineProps({
  animate: { type: Boolean, default: false }
})

let played = false

const instance = getCurrentInstance()
const reduceMotion = typeof window !== 'undefined' && window.matchMedia
  ? window.matchMedia('(prefers-reduced-motion: reduce)').matches
  : false

// render 绘制站点品牌印章图案。
function render() {
  const tree = instance?.subTree
  const wrapper = tree && tree.el && tree.el.nodeType === 1 ? tree.el : null
  if (!wrapper) return
  let svg = wrapper.querySelector('svg')
  if (!svg) {
    svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg')
    svg.setAttribute('viewBox', '0 0 40 40')
    wrapper.appendChild(svg)
  }
  drawBrandMark(svg)
  // 首页才播（header 的 Logo）。用 location 判断而非 prop，避开 SSR/hydrate 与
  // route 初始化先后问题；模块级 played 保证整次会话只播一次。
  const onHome = typeof window !== 'undefined' && window.location.pathname === '/'
  const shouldAnimate = props.animate && onHome && !played && !reduceMotion
  svg.classList.toggle('is-drawing', shouldAnimate)
  if (shouldAnimate) {
    played = true
    // 只量出长度写进 CSS 变量；偏移全交给 CSS（初始 --len，hover 无关）。
    svg.querySelectorAll('path').forEach((path) => {
      const length = typeof path.getTotalLength === 'function' ? path.getTotalLength() : 120
      path.style.strokeDasharray = String(length)
      path.style.setProperty('--draw-len', String(length))
    })
    // 先渲染初始态（offset 满），下一帧加 .is-drawn 触发过渡到 0。
    svg.classList.add('is-drawing')
    requestAnimationFrame(() => requestAnimationFrame(() => svg.classList.add('is-drawn')))
  } else {
    svg.classList.remove('is-drawing', 'is-drawn')
  }
}

onMounted(() => nextTick(render))
watch(
  () => ui.theme,
  () => nextTick(render)
)
</script>

<template>
  <span class="brand-mark-svg" aria-hidden="true"></span>
</template>
