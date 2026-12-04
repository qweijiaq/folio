<script setup>
import { computed } from 'vue'

const props = defineProps({
  progress: { type: Number, default: 0 },
  // level：0–4 阅读温度档，控制末端小圆点颜色（只用现有变量，不引入新色）。
  level: { type: Number, default: 0 }
})

const scale = computed(() => Math.min(1, Math.max(0, props.progress / 100)))
const clampedLevel = computed(() => Math.min(4, Math.max(0, Math.round(props.level))))
</script>

<template>
  <div class="reading-bar" :class="`temp-${clampedLevel}`" aria-hidden="true">
    <span :style="{ transform: `scaleX(${scale})` }"></span>
    <!-- 末端温度点：随进度移动、随档位变色；只改透明度与位移，减少动效时静止 -->
    <i class="reading-temp-dot" :style="{ left: `${scale * 100}%` }"></i>
  </div>
</template>
