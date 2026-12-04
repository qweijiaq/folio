<script setup>
import { computed } from 'vue'
import { buildPath, isRead } from '../utils/learningPath'
import Icon from './Icon.vue'

// 学习路径：把合集文章排成纵向连线卡片。已读打勾（来自 /me/history，未登录则不打）。
const props = defineProps({
  items: { type: Array, default: () => [] },
  history: { type: Array, default: () => [] }
})

const path = computed(() => buildPath(props.items))
const readIds = computed(() => {
  const set = new Set()
  for (const item of path.value) {
    if (isRead(item.id, props.history)) set.add(item.id)
  }
  return set
})
</script>

<template>
  <div class="learning-path">
    <p class="learning-path-note">按顺序读更连贯。时长按约 300 字/分钟估算（含标题与摘要）。</p>
    <ol class="about-timeline learning-path-list">
      <li v-for="item in path" :key="item.id" :class="{ 'is-read': readIds.has(item.id) }">
        <span class="learning-path-order">{{ item.order }}</span>
        <RouterLink :to="`/articles/${item.id}`" class="learning-path-title">{{ item.title }}</RouterLink>
        <p v-if="item.abstract" class="learning-path-abstract">{{ item.abstract }}</p>
        <p class="learning-path-meta">
          约 {{ item.minutes }} 分钟
          <span v-if="readIds.has(item.id)" class="learning-path-read">
            <Icon name="check" :size="12" /> 已读
          </span>
        </p>
      </li>
    </ol>
  </div>
</template>
