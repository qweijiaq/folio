<script setup>
import { ref } from 'vue'
import Icon from './Icon.vue'

defineOptions({ inheritAttrs: false })
defineProps({ clearable: Boolean, disabled: Boolean, readonly: Boolean })
const model = defineModel({ default: '' })
const input = ref(null)
// focus 聚焦输入框。
function focus() { input.value?.focus() }
// clear 清空输入框内容。
function clear() {
  model.value = ''
  focus()
}
defineExpose({ focus })
</script>

<template>
  <div class="text-field">
    <input ref="input" v-bind="$attrs" v-model="model" :disabled="disabled" :readonly="readonly" />
    <button v-if="clearable && model && !disabled && !readonly" type="button"
      class="icon-btn" aria-label="清空输入" @click="clear"><Icon name="close" :size="15" /></button>
  </div>
</template>

<style scoped>
.text-field { position: relative; min-width: 0; }
.text-field > input { appearance: none; width: 100%; font-variant-numeric: tabular-nums; }
.text-field > input:has(+ button) { padding-inline-end: var(--space-5); }
.text-field > button { position: absolute; right: var(--space-half); top: 50%; transform: translateY(-50%); }
</style>
