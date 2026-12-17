<script setup>
import { ref } from 'vue'
import Icon from './Icon.vue'
import { useModal } from '../composables/useModal'

const props = defineProps({ title: String, busy: Boolean })
const emit = defineEmits(['close'])
const panel = ref(null)
function close() {
  if (!props.busy) emit('close')
}
useModal(ref(true), { containerRef: panel, onClose: close })
</script>

<template>
  <Teleport to="body">
    <Transition name="palette" appear>
      <div class="confirm-overlay panel-shade" @mousedown.self="close">
        <section ref="panel" class="panel-dialog" tabindex="-1" role="dialog" aria-modal="true" :aria-label="title">
          <header class="panel-head panel-head--row">
            <h2>{{ title }}</h2>
            <button class="icon-btn" type="button" aria-label="关闭" :disabled="busy" @click="close"><Icon name="close" :size="18" /></button>
          </header>
          <slot />
        </section>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
.panel-shade { z-index: var(--z-modal); padding: var(--space-3); }
.panel-dialog > .panel-head {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: var(--space-1);
}
.panel-dialog > .panel-head h2 { font-size: var(--fs-subtitle); letter-spacing: normal; }
.panel-dialog {
  width: min(100%, 34rem);
  max-height: calc(100dvh - var(--space-6));
  overflow-y: auto;
  overscroll-behavior: contain;
  padding: clamp(var(--space-3), 5vw, var(--space-6));
  background: var(--surface);
  color: var(--ink);
  border: var(--line-width) solid var(--line-strong);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-lg);
}
</style>
