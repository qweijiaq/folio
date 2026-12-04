<script setup>
import { computed } from 'vue'
import { festivalOf } from '../utils/festival'

// 节日装饰：开启开关且当天命中节日时，在页面右下角显示一枚手绘风格小标记 + 一句短文案。
// 纯前端按本地日期判断；pointer-events:none 不挡点击；尺寸 ≤120px。
const props = defineProps({
  enabled: { type: Boolean, default: false }
})

const festival = computed(() => (props.enabled ? festivalOf(new Date()) : null))
</script>

<template>
  <div v-if="festival" class="festival-decor" aria-hidden="true">
    <span class="festival-mark">✦</span>
    <p class="festival-text">{{ festival.name }} · {{ festival.greeting }}</p>
  </div>
</template>
