<script setup>
import Icon from './Icon.vue'
import { computed } from 'vue'
const props = defineProps({ groups: Array, current: String, label: String, secondary: Boolean })
const emit = defineEmits(['select'])
const activeGroup = computed(() => props.groups.flatMap(group => group.items)
  .find(item => item.pages.some(([key]) => key === props.current)))
</script>

<template>
  <nav v-if="!secondary" class="me-nav" :aria-label="label">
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
.panel-tabs { flex-wrap: wrap; margin-bottom: var(--space-4); }
</style>
