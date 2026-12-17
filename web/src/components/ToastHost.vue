<script setup>
import { useRoute } from 'vue-router'
import { useVersionCheck } from '../composables/useVersionCheck'
import { toasts } from '../stores/toast'

const route = useRoute()
const { available, later, refresh } = useVersionCheck(route)
</script>

<template>
  <div class="toast-stack" aria-live="polite">
    <div v-if="available" class="toast update-notice">
      <span>Folio 有新版本</span>
      <button type="button" @click="refresh">{{ route.name === 'write' ? '保护草稿并刷新' : '刷新页面' }}</button>
      <button type="button" @click="later">稍后</button>
    </div>
    <TransitionGroup name="toast">
      <div v-for="item in toasts" :key="item.id" class="toast" :class="`toast--${item.type}`">
        {{ item.message }}
      </div>
    </TransitionGroup>
  </div>
</template>
