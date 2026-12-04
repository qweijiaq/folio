<script setup>
import RoughAccent from './RoughAccent.vue'

// 手绘下划线链接：在 .text-link 的基础上叠一条 rough.js 下划线，hover / 键盘聚焦时
// 用 stroke-dashoffset 描一遍（≤240ms）。只给 About 等指定区域用，不全局套用。
// 通过 RouterLink / <a> 二选一渲染，保持键盘可达与原有语义。
const props = defineProps({
  to: { type: [String, Object], default: null },
  href: { type: String, default: '' },
  external: { type: Boolean, default: false }
})
</script>

<template>
  <component
    :is="to ? 'RouterLink' : 'a'"
    class="text-link sketch-link"
    v-bind="to ? { to } : { href, target: external ? '_blank' : undefined, rel: external ? 'noopener noreferrer' : undefined }"
  >
    <span class="sketch-link-label"><slot /></span>
    <RoughAccent class="sketch-link-line" variant="underline" interactive />
  </component>
</template>
