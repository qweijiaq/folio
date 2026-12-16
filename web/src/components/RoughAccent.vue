<script setup>
import { getCurrentInstance, nextTick, onMounted, watch } from 'vue'
import { ui } from '../stores/ui'
import { drawAccent } from '../utils/sketch'

const props = defineProps({
  variant: { type: String, default: 'underline' },
  tone: { type: String, default: 'accent' },
  // interactive：供链接 hover/focus 描边动画。这里只负责给路径量出 dash 长度，
  // 动画本身由父元素的 :hover / :focus-visible 通过 CSS 变量驱动（无 JS、无定时器）。
  interactive: { type: Boolean, default: false }
})

const instance = getCurrentInstance()
const boxes = {
  underline: '0 0 200 18',
  squiggle: '0 0 200 24',
  circle: '0 0 200 80',
  arrow: '0 0 200 24'
}

// rootElement 查找组件挂载的根元素。
function rootElement() {
  const tree = instance?.subTree
  return tree && tree.el && tree.el.nodeType === 1 ? tree.el : null
}

// render 绘制手绘质感装饰线。
function render() {
  const wrapper = rootElement()
  if (!wrapper) return
  let svg = wrapper.querySelector('svg')
  if (!svg) {
    svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg')
    wrapper.appendChild(svg)
  }
  svg.setAttribute('viewBox', boxes[props.variant] || boxes.underline)
  svg.setAttribute('preserveAspectRatio', props.variant === 'circle' ? 'xMidYMid meet' : 'none')
  drawAccent(svg, props.variant, props.tone)
  if (props.interactive) {
    svg.querySelectorAll('path').forEach((path) => {
      const length = typeof path.getTotalLength === 'function' ? path.getTotalLength() : 200
      // 动画全部由 CSS 通过 --dash-length 变量驱动：内联只提供长度，
      // 不写 stroke-dashoffset 内联值，否则会盖过 :hover 规则。
      path.style.strokeDasharray = String(length)
      path.style.setProperty('--dash-length', String(length))
    })
  }
}

onMounted(() => nextTick(render))
watch(
  () => [props.variant, props.tone, ui.theme],
  () => nextTick(render)
)
</script>

<template>
  <span
    class="rough-accent"
    :class="[`rough-accent--${variant}`, { 'rough-accent--interactive': interactive }]"
    aria-hidden="true"
  ></span>
</template>
