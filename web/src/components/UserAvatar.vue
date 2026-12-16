<script setup>
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { ui } from '../stores/ui'
import { computeCoverSize, drawAvatar } from '../utils/sketch'

const props = defineProps({
  username: { type: String, default: '' },
  nickname: { type: String, default: '' },
  size: { type: Number, default: 40 },
  eager: Boolean
})

const canvas = ref(null)
const label = computed(() => props.nickname || props.username || '读者')

// 头像的 CSS 尺寸来自 props.size（正方形），所以画布尺寸可以一次算准，
// 不需要 ResizeObserver 再回调一遍——那正是以前每个头像画两遍的来源。
const backingSize = computed(() => computeCoverSize(props.size, globalThis.devicePixelRatio || 1).w)

// render 根据用户名生成头像图案。
function render() {
  const el = canvas.value
  if (!el) return
  const side = backingSize.value
  if (el.width !== side) el.width = side
  if (el.height !== side) el.height = side
  drawAvatar(el, {
    seed: props.username || label.value,
    label: label.value
  })
}

onMounted(() => {
  // 顶栏接管时同步绘制，列表中的头像仍批量延后到下一帧。
  if (props.eager) render()
  else requestAnimationFrame(render)
})

watch(
  () => [props.username, props.nickname, props.size, ui.theme],
  () => nextTick(render)
)
</script>

<template>
  <canvas
    ref="canvas"
    class="avatar"
    width="2"
    height="2"
    role="img"
    :aria-label="`${label}的手绘头像`"
    :style="{ width: size + 'px', height: size + 'px' }"
  />
</template>
