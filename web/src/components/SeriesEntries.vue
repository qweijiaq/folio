<script setup>
import { onMounted, ref } from 'vue'
import { kindDetailPath } from '../utils/kinds'

defineProps({
  items: { type: Array, required: true },
  current: { type: Number, required: true }
})
const list = ref(null)

onMounted(() => {
  const box = list.value
  const active = box.querySelector('[aria-current="page"]')
  if (!active) return
  const rect = active.getBoundingClientRect()
  const bounds = box.getBoundingClientRect()
  if (rect.top < bounds.top || rect.bottom > bounds.bottom) {
    box.scrollTop = rect.top - bounds.top - (box.clientHeight - rect.height) / 2
  }
})
</script>

<template>
  <div ref="list" class="series-entries">
    <RouterLink v-for="(item, index) in items" :key="item.id"
      :to="kindDetailPath(item.kind, item.id)" class="series-rail-entry"
      :aria-current="item.id === current ? 'page' : undefined">
      <span aria-hidden="true">{{ String(index + 1).padStart(2, '0') }}</span>
      <span>{{ item.title }}</span>
    </RouterLink>
  </div>
</template>
