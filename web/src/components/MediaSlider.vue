<script setup>
const props = defineProps({
  value: { type: Number, required: true },
  max: { type: Number, required: true },
  step: { type: Number, required: true },
  label: { type: String, required: true },
  description: { type: String, required: true }
})
const emit = defineEmits(['change'])
function change(n) {
  if (props.max > 0) emit('change', Math.min(props.max, Math.max(0, n)))
}
function drag(event) {
  const el = event.currentTarget
  if (event.type === 'pointerdown') {
    if (event.button !== 0 || !props.max) return
    el.setPointerCapture(event.pointerId)
    el.focus({ preventScroll: true })
  }
  if (!el.hasPointerCapture(event.pointerId)) return
  const rect = el.getBoundingClientRect()
  change(props.max * (event.clientX - rect.left) / rect.width)
}
function key(event) {
  const target = {
    ArrowLeft: props.value - props.step, ArrowDown: props.value - props.step,
    ArrowRight: props.value + props.step, ArrowUp: props.value + props.step,
    Home: 0, End: props.max
  }[event.key]
  if (typeof target !== 'number') return
  event.preventDefault()
  event.stopPropagation()
  change(target)
}
</script>

<template>
  <div class="media-slider" role="slider" :tabindex="max ? 0 : -1" :aria-disabled="!max"
    :aria-label="label" aria-valuemin="0" :aria-valuemax="max" :aria-valuenow="value" :aria-valuetext="description"
    @pointerdown="drag" @pointermove="drag" @keydown="key">
    <div class="track"><div class="played" :style="{ width: (max ? value / max * 100 : 0) + '%' }"></div></div>
  </div>
</template>

<style scoped>
.media-slider { display: grid; align-items: center; height: var(--space-5); cursor: pointer; touch-action: none; }
.media-slider[aria-disabled=true] { opacity: .5; cursor: default; }
.track { height: var(--space-half); background: var(--line-input); border-radius: var(--radius-xs); }
.played { height: 100%; position: relative; background: var(--accent); border-radius: inherit; }
.played::after { content: ""; position: absolute; right: 0; top: 50%; transform: translate(50%,-50%); width: var(--space-compact); height: var(--space-compact); border-radius: 50%; background: var(--accent); }
</style>
