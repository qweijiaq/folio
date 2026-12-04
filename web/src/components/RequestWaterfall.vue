<script setup>
import { computed } from 'vue'

// 请求瀑布：把本次页面加载的 Resource Timing 画成相对时间轴。
// 明确标注「本次页面加载」而不是历史回放；条目 hover 有毫秒数，
// 长 URL 截断显示但 title 保留完整（已剥掉 query，避免泄露 token）。
const props = defineProps({
  items: { type: Array, default: () => [] }
})

const list = computed(() => props.items || [])
const maxEnd = computed(() => list.value.reduce((max, item) => Math.max(max, item.end || 0), 0))

function titleOf(item) {
  return `${item.name}\nstart ${Math.round(item.startTime)}ms · ${Math.round(item.duration)}ms · ${item.initiatorType}`
}
</script>

<template>
  <div class="request-waterfall">
    <p v-if="!list.length" class="muted">本次加载还没有可展示的资源条目。</p>
    <ol v-else class="request-waterfall-list">
      <li v-for="(item, index) in list" :key="`${item.name}-${index}`" class="request-waterfall-row" :title="titleOf(item)">
        <span class="request-waterfall-name">{{ item.shortName }}</span>
        <span class="request-waterfall-track" aria-hidden="true">
          <span
            class="request-waterfall-bar"
            :class="`tone-${item.tone}`"
            :style="{ left: `${item.offsetRatio * 100}%`, width: `${Math.max(item.widthRatio * 100, 2)}%` }"
          ></span>
        </span>
        <span class="request-waterfall-ms">{{ Math.round(item.duration) }}ms</span>
      </li>
    </ol>
    <p v-if="list.length" class="request-waterfall-foot">
      共 {{ list.length }} 条请求，时间轴总计约 {{ Math.round(maxEnd) }}ms。本次页面加载，不是历史回放。
    </p>
  </div>
</template>
