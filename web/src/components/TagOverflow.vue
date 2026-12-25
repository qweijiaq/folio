<script setup>
// 单行标签列表：超出 max 个自动折叠成 +N，防止长标签列表把卡片或表格撑变形。
import { computed, ref } from 'vue'

const props = defineProps({
  tags: { type: Array, default: () => [] },
  max: { type: Number, default: 3 },
  expandable: { type: Boolean, default: false },
  prefix: { type: String, default: '#' }
})

const expanded = ref(false)

const normalized = computed(() =>
  (props.tags || []).map((t) => (typeof t === 'string' ? { name: t, label: t } : { ...t, label: t.name ?? t.label ?? '' }))
)
const shown = computed(() => (expanded.value ? normalized.value : normalized.value.slice(0, props.max)))
const hidden = computed(() => (expanded.value ? [] : normalized.value.slice(props.max)))
const hiddenTitle = computed(() => hidden.value.map((t) => `${props.prefix}${t.label}`).join(' · '))
</script>

<template>
  <div v-if="normalized.length" class="tag-overflow" :class="{ 'is-expanded': expanded }">
    <template v-for="item in shown" :key="item.label">
      <slot :item="item"><span class="tag-overflow-item">{{ prefix }}{{ item.label }}</span></slot>
    </template>
    <button
      v-if="normalized.length > max && expandable"
      type="button"
      class="tag-overflow-more tag-overflow-more--btn"
      :aria-expanded="expanded"
      :title="expanded ? '收起标签' : hiddenTitle"
      @click.prevent.stop="expanded = !expanded"
    >
      {{ expanded ? '收起' : '+' + hidden.length }}
    </button>
    <span v-else-if="hidden.length" class="tag-overflow-more" :title="hiddenTitle">
      +{{ hidden.length }}
    </span>
  </div>
</template>
