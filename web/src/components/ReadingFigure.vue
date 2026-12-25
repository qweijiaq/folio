<script setup>
import { computed, onBeforeUnmount, onMounted, ref, useId } from 'vue'
import Icon from './Icon.vue'

const props = defineProps({ figure: { type: Object, required: true } })
const root = ref(null)
const captionId = useId()
const current = ref(0)
const last = computed(() => props.figure.steps.length - 1)
const playing = ref(false)
const started = ref(false)
const motion = window.matchMedia('(prefers-reduced-motion: reduce)')
const reduced = ref(motion.matches)
let observer
let timer

// 自动示范只开始一次。离开画面、隐藏标签页或用户接管都会清除下一步。
function stop() {
  clearTimeout(timer)
  playing.value = false
  started.value = true
}

function choose(index) {
  stop()
  current.value = index
}

function play() {
  if (playing.value) return stop()
  if (motion.matches) return choose(0)
  started.value = true
  playing.value = true
  current.value = 0
  const advance = () => {
    current.value++
    if (current.value === last.value) stop()
    else timer = setTimeout(advance, 3200)
  }
  timer = setTimeout(advance, 3200)
}

function visibilityChange() {
  if (document.hidden && playing.value) stop()
}

function motionChange() {
  reduced.value = motion.matches
  if (motion.matches && playing.value) choose(last.value)
}

onMounted(() => {
  if (props.figure.kind !== 'steps') return
  if (motion.matches) choose(last.value)
  if (typeof IntersectionObserver !== 'undefined') {
    observer = new IntersectionObserver(([entry]) => {
      if (entry.intersectionRatio >= .55 && !started.value && !document.hidden) play()
      else if (!entry.isIntersecting && playing.value) stop()
    }, { threshold: [0, .55] })
    observer.observe(root.value)
  }
  document.addEventListener('visibilitychange', visibilityChange)
  motion.addEventListener('change', motionChange)
})
onBeforeUnmount(() => {
  stop()
  observer?.disconnect()
  document.removeEventListener('visibilitychange', visibilityChange)
  motion.removeEventListener('change', motionChange)
})

const split = ref(50)
let pendingTouch = null
const clamp = value => Math.min(100, Math.max(0, Math.round(value)))
function move(event) {
  const el = event.currentTarget
  if (event.type === 'pointerdown') {
    if (!event.isPrimary || event.button !== 0) return
    el.setPointerCapture(event.pointerId)
    el.focus({ preventScroll: true })
    // 竖向翻页不改图。等手势方向确定，或在原位抬手时再设置分界线。
    pendingTouch = event.pointerType === 'touch' ? event.clientX : null
    if (pendingTouch !== null) return
  }
  if (!el.hasPointerCapture(event.pointerId)) return
  if (pendingTouch !== null && event.type === 'pointermove' && Math.abs(event.clientX - pendingTouch) < 5) return
  pendingTouch = null
  const rect = el.getBoundingClientRect()
  split.value = clamp(100 * (event.clientX - rect.left) / rect.width)
}
function adjust(event) {
  const n = split.value
  const values = { ArrowLeft: n - 5, ArrowDown: n - 5, ArrowRight: n + 5, ArrowUp: n + 5, Home: 0, End: 100 }
  if (!Object.hasOwn(values, event.key)) return
  event.preventDefault()
  split.value = clamp(values[event.key])
}
</script>

<template>
  <figure ref="root" class="reader-figure" :aria-labelledby="figure.caption ? captionId : undefined" @click.stop>
    <div v-if="figure.kind === 'steps'" class="step-frame" @focusin="stop">
      <div class="step-flow" role="group" aria-label="演示步骤">
        <template v-for="(step, i) in figure.steps" :key="i">
          <Icon v-if="i" name="arrowRight" :size="18" class="flow-arrow" />
          <button type="button" class="flow-label" :aria-pressed="current === i"
            @click="choose(i)">
            {{ step.label }}
            <svg v-if="current === i" :key="started" viewBox="0 0 120 56" preserveAspectRatio="none" aria-hidden="true">
              <path pathLength="1" d="M91 6C55 -2 4 9 3 29S63 60 99 46 114 4 66 5" />
            </svg>
          </button>
        </template>
      </div>
      <div class="step-details" :aria-live="playing ? 'off' : 'polite'">
        <span v-for="(step, i) in figure.steps" :key="i" :data-step="step.label" :aria-hidden="current !== i">{{ step.detail }}</span>
      </div>
      <div class="step-tools">
        <button type="button" aria-label="上一步" :disabled="!current" @click="choose(current - 1)">
          <Icon name="arrowLeft" :size="16" />
        </button>
        <span>{{ current + 1 }} / {{ figure.steps.length }}</span>
        <button type="button" aria-label="下一步" :disabled="current === last" @click="choose(current + 1)">
          <Icon name="arrowRight" :size="16" />
        </button>
        <button type="button" class="step-play" :aria-label="reduced ? '回到第一步' : playing ? '暂停演示' : '重播演示'"
          @mousedown.prevent @click="play">
          <svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true">
            <path v-if="playing" d="M8 5v14m8-14v14" />
            <path v-else d="M4 4v6h6M4 10a8 8 0 1 1 1 7" />
          </svg>
        </button>
      </div>
    </div>
    <template v-else>
      <div class="compare-frame" role="slider" tabindex="0" aria-valuemin="0" aria-valuemax="100"
        :aria-label="figure.images[0].alt + '与' + figure.images[1].alt + '对比'"
        :aria-valuenow="split" :aria-valuetext="figure.images[0].alt + '占 ' + split + '%'"
        :style="{ '--split': split + '%' }" @pointerdown="move" @pointermove="move" @pointerup="move" @keydown="adjust">
        <img v-for="(img, i) in figure.images" :key="i" :src="img.src" :alt="img.alt" loading="lazy" draggable="false" />
        <span class="compare-grip" aria-hidden="true">
          <svg width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5">
            <path d="m7 6-4 4 4 4m6-8 4 4-4 4"/>
          </svg>
        </span>
      </div>
      <div class="compare-labels">
        <button v-for="(img, i) in figure.images" :key="i" type="button" :aria-pressed="split === (i ? 0 : 100)"
          @click="split = i ? 0 : 100">{{ img.alt }}</button>
      </div>
    </template>
    <figcaption v-if="figure.caption" :id="captionId">{{ figure.caption }}</figcaption>
  </figure>
</template>

<style scoped>
.reader-figure {
  margin: 0;
  font: var(--fs-small)/1.75 var(--sans);
  color: var(--ink);
  overflow-wrap: anywhere;
}
.step-frame, .compare-frame {
  position: relative;
  background: var(--surface-2);
  border-radius: var(--radius-figure);
}
.reader-figure button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: var(--size-icon-btn);
  min-width: var(--size-icon-btn);
  padding: 0;
  border: 0;
  color: var(--ink-soft);
  background: transparent;
  font: inherit;
  cursor: pointer;
  transition: color var(--dur-base), background var(--dur-base);
}
.reader-figure :is(button, [role=slider]):focus-visible {
  outline: var(--line-width-heavy) solid var(--ink);
  outline-offset: var(--space-half);
}
.reader-figure button:is(:hover, [aria-pressed=true]) { color: var(--ink); }
.reader-figure button[aria-pressed=true] { font-weight: 600; }
.step-frame { padding: var(--space-7) var(--space-3) var(--space-2); }
.step-flow, .step-tools {
  display: flex;
  align-items: center;
  justify-content: center;
}
.step-flow { gap: clamp(var(--space-1), 3cqw, var(--space-4)); }
.flow-arrow { flex: none; color: var(--ink-faint); }
.step-flow .flow-label {
  position: relative;
  min-width: 0;
  max-width: 10em;
  padding-inline: var(--space-1);
  font-size: var(--fs-body);
  line-height: 1.55;
  text-wrap: balance;
}
.flow-label svg {
  position: absolute;
  inset: -22% -14%;
  max-width: none;
  width: 128%;
  height: 148%;
  pointer-events: none;
  overflow: visible;
}
.flow-label path {
  vector-effect: non-scaling-stroke;
  stroke: var(--pen-stroke);
  stroke-width: 1.55;
  stroke-linecap: round;
  fill: none;
}
.step-details {
  display: grid;
  margin: var(--space-5) auto var(--space-3);
  max-width: 32em;
  color: var(--ink-soft);
  text-wrap: pretty;
}
.step-details span { grid-area: 1 / 1; }
.step-details [aria-hidden=true] { visibility: hidden; }
.step-tools {
  gap: var(--space-1);
  font: var(--fs-meta)/1.5 var(--mono);
  color: var(--ink-soft);
}
.step-tools button { border-radius: 50%; }
.step-tools button:hover { background: var(--surface-3); }
.step-tools button:disabled { color: var(--line-input); background: transparent; box-shadow: none; cursor: default; }
.step-play { position: absolute; right: var(--space-2); }

.compare-frame {
  cursor: ew-resize;
  touch-action: pan-y pinch-zoom;
  user-select: none;
  overflow: hidden;
}
.prose .compare-frame img {
  display: block;
  width: 100%;
  margin: 0;
  border: 0;
  pointer-events: none;
}
.prose .compare-frame img:first-child {
  position: absolute;
  inset: 0;
  height: 100%;
  object-fit: contain;
  background: var(--surface-2);
  clip-path: inset(0 calc(100% - var(--split)) 0 0);
}
.compare-frame::after {
  content: "";
  position: absolute;
  inset: 0 auto 0 var(--split);
  width: var(--line-width-heavy);
  background: var(--ink);
  box-shadow: 0 0 0 var(--line-width) var(--paper);
}
.compare-grip {
  position: absolute;
  z-index: 1;
  top: 50%;
  left: clamp(var(--space-inset), var(--split), 100% - var(--space-inset));
  transform: translate(-50%, -50%);
  display: grid;
  place-items: center;
  width: var(--space-5);
  height: var(--space-5);
  color: var(--paper);
  background: var(--ink);
  box-shadow: 0 0 0 var(--line-width-heavy) var(--paper);
  border-radius: 50%;
}
.compare-labels { display: flex; justify-content: space-between; gap: var(--space-2); font-size: var(--fs-meta); }
@container (max-width: 490px) {
  .step-play { position: static; }
  .step-frame { padding: var(--space-4) var(--space-2) var(--space-1); }
  .step-flow { gap: var(--space-1); }
  .step-flow .flow-label { font-size: var(--fs-small); padding-inline: var(--space-half); }
  .step-details { margin: var(--space-3) auto var(--space-2); }
  .step-flow:has(button:nth-of-type(4)) { flex-direction: column; }
  .step-flow:has(button:nth-of-type(4)) .flow-arrow { transform: rotate(90deg); }
}
@media (prefers-reduced-motion: no-preference) {
  .flow-label path { stroke-dasharray: 1; animation: ink-circle var(--dur-draw) var(--ease-draw) both; }
  .step-details [aria-hidden=false] { animation: explain var(--dur-slow) var(--ease-out); }
}
@keyframes ink-circle { from { stroke-dashoffset: 1; } to { stroke-dashoffset: 0; } }
@keyframes explain { from { opacity: 0; transform: translateY(3px); } }
@media print {
  .step-tools, .step-flow, .compare-grip, .compare-frame::after, .compare-labels { display: none; }
  .step-details { display: block; }
  .step-details [aria-hidden] { display: block; visibility: visible; }
  .step-details span::before { content: attr(data-step) "　"; font-weight: 600; }
  .prose .compare-frame img:first-child { position: static; height: auto; clip-path: none; }
}
</style>
