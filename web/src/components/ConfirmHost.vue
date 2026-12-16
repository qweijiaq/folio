<script setup>
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { useModal } from '../composables/useModal'
import { confirmState, resolveConfirm } from '../stores/confirm'

const panel = ref(null)
const confirmButton = ref(null)
const cancelButton = ref(null)

// close 关闭确认框并返回结果。
function close(value) {
  resolveConfirm(value)
}

// onKeydown 处理确认框的 Esc 与回车按键。
function onKeydown(event) {
  if (!confirmState.open) return
  if (event.key === 'Escape') {
    event.preventDefault()
    close(false)
  } else if (event.key === 'Enter') {
    const tag = (event.target.tagName || '').toLowerCase()
    if (tag === 'button') return
    event.preventDefault()
    close(true)
  }
}

useModal(() => confirmState.open, {
  containerRef: panel,
  onClose: () => close(false),
  focusOnOpen: () => {
    const target = confirmState.danger ? cancelButton : confirmButton
    target.value?.focus({ preventScroll: true })
  }
})

onMounted(() => window.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))
</script>

<template>
  <Teleport to="body">
    <Transition name="confirm">
      <div v-if="confirmState.open" class="confirm-overlay" @mousedown.self="close(false)">
        <section
          ref="panel"
          class="confirm-panel"
          role="alertdialog"
          aria-modal="true"
          aria-labelledby="confirm-title"
          aria-describedby="confirm-message"
        >
          <span class="eyebrow">确认操作</span>
          <h2 id="confirm-title">{{ confirmState.title }}</h2>
          <p id="confirm-message" class="confirm-message">{{ confirmState.message }}</p>
          <div class="confirm-actions">
            <button ref="cancelButton" class="btn btn-ghost btn-sm" type="button" @click="close(false)">
              {{ confirmState.cancelText }}
            </button>
            <button
              ref="confirmButton"
              class="btn btn-sm"
              :class="confirmState.danger ? 'confirm-danger' : 'btn-primary'"
              type="button"
              @click="close(true)"
            >
              {{ confirmState.confirmText }}
            </button>
          </div>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>
