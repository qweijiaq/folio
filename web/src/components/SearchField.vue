<script setup>
import Icon from './Icon.vue'
import TextField from './TextField.vue'

const value = defineModel({ type: String, default: '' })
const emit = defineEmits(['submit'])
</script>

<template>
  <form role="search" class="search-form" @submit.prevent="emit('submit')">
    <Icon name="search" :size="18" />
    <TextField v-model="value" type="search" aria-label="搜索" placeholder="搜索文章、文档或标签" clearable />
    <button class="btn btn-primary" type="submit">搜索</button>
  </form>
</template>

<style scoped>
.search-form .text-field { flex: 1; }
.search-form > svg { flex: none; }
.search-form :deep(input[type=search]) { appearance: none; background: transparent; border: none; box-shadow: none; }
.search-form :deep(input::-webkit-search-cancel-button) { display: none; }
</style>
