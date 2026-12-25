<script setup>
import Icon from './Icon.vue'
import { computed, onMounted, onBeforeUnmount, ref, watch } from 'vue'
const props = defineProps({ groups: Array, current: String, label: String, secondary: Boolean })
const emit = defineEmits(['select'])
const activeGroup = computed(() => props.groups.flatMap(group => group.items)
  .find(item => item.pages.some(([key]) => key === props.current)))

// 窄屏直达子页或后退时，只滚动导航本身，避免把内容卷出视口。
const nav = ref(null)
function revealCurrent() {
  const bar = nav.value
  const active = bar?.querySelector('[aria-current]')
  if (!active || bar.scrollWidth <= bar.clientWidth) return
  const rect = active.getBoundingClientRect()
  const bounds = bar.getBoundingClientRect()
  if (rect.left < bounds.left || rect.right > bounds.right) {
    bar.scrollLeft += rect.left - bounds.left - (bar.clientWidth - rect.width) / 2
  }
}
let observer
onMounted(() => {
  if (!nav.value) return
  observer = new ResizeObserver(revealCurrent)
  observer.observe(nav.value)
})
watch(() => props.current, revealCurrent, { flush: 'post' })
onBeforeUnmount(() => observer?.disconnect())
</script>

<template>
  <nav v-if="!secondary" ref="nav" class="me-nav" :aria-label="label">
    <div v-for="group in groups" :key="group.label" class="me-nav-group">
      <span v-if="group.label" class="me-nav-group-label">{{ group.label }}</span>
      <button v-for="item in group.items" :key="item.label" type="button"
        :class="{ active: item === activeGroup }" :aria-current="item === activeGroup ? 'true' : undefined"
        @click="emit('select', item.pages[0][0])">
        <Icon :name="item.icon" :size="16" />
        <span>{{ item.label }}</span>
        <span v-if="item.count" class="me-nav-count">{{ item.count }}</span>
      </button>
    </div>
  </nav>
  <nav v-else-if="activeGroup?.pages.length > 1" class="tabs panel-tabs" :aria-label="activeGroup.label">
    <button v-for="[key, title] in activeGroup.pages" :key="key" type="button"
      :class="{ active: current === key }" :aria-pressed="current === key" @click="emit('select', key)">
      {{ title }}
    </button>
  </nav>
</template>

<style scoped>
.panel-tabs { flex-wrap: wrap; column-gap: var(--space-inset); margin-bottom: var(--space-3); }
.panel-tabs button { padding-inline: 0; color: var(--ink-faint); }
.panel-tabs button:is(.active, :hover) { background: transparent; color: var(--ink); }
.panel-tabs button.active { font-weight: 600; }
@media (max-width: 900px) {
  .panel-tabs { margin-bottom: var(--space-2); }
}
</style>
