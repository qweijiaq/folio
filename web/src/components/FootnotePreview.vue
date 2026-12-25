<script setup>
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'

const props = defineProps({ root: Object, html: String, annotations: Array })
const tip = ref(null)
const note = ref(null)
let trigger
let anchorRect
let dismiss

function close() {
  clearTimeout(dismiss)
  trigger?.removeAttribute('aria-describedby')
  if (trigger?.matches('.annotation-ref')) trigger.setAttribute('aria-expanded', 'false')
  anchorRect = null
  trigger = null
  note.value = null
}

function stay() {
  clearTimeout(dismiss)
}
function leave() {
  stay()
  dismiss = setTimeout(close, 180)
}

function target(link) {
  return document.getElementById(link.hash.slice(1))
}

async function show(link) {
  close()
  const id = link.id + '-preview'
  if (link.matches('.annotation-ref')) {
    const annotation = props.annotations?.[Number(link.dataset.note) - 1]
    if (!annotation) return
    note.value = { id, text: annotation.text, author: true }
    link.setAttribute('aria-expanded', 'true')
  } else {
    const item = target(link)
    if (!item || !props.root?.contains(item)) return
    const copy = item.cloneNode(true)
    copy.querySelectorAll('.footnote-backref, .katex-mathml, .folio-diagram').forEach(el => el.remove())
    note.value = { id, number: link.textContent, text: copy.textContent.trim() }
  }
  trigger = link
  link.setAttribute('aria-describedby', note.value.id)
  await nextTick()
  if (trigger !== link || !tip.value) return
  const rect = link.getBoundingClientRect()
  anchorRect = rect
  const box = tip.value.getBoundingClientRect()
  const x = Math.max(16, Math.min(rect.left - 16, innerWidth - box.width - 16))
  const y = rect.bottom + box.height + 12 < innerHeight ? rect.bottom + 6 : rect.top - box.height - 6
  tip.value.style.left = x + 'px'
  tip.value.style.top = Math.max(8, y) + 'px'
}

function jump(link) {
  const item = target(link)
  if (!item || !props.root?.contains(item)) return
  close()
  for (let el = item.parentElement; el && el !== props.root; el = el.parentElement) {
    if (el.matches('.md-fold-body[hidden]')) {
      el.hidden = false
      el.previousElementSibling.setAttribute('aria-expanded', 'true')
    }
  }
  if (!item.matches('a')) item.tabIndex = -1
  item.focus({ preventScroll: true })
  item.scrollIntoView({ block: 'center' })
}

function hover(event) {
  const link = event.target.closest('.footnote-ref a')
  if (link && event.pointerType === 'mouse') show(link)
}
function click(event) {
  const annotation = event.target.closest('.annotation-ref')
  if (annotation) {
    if (annotation === trigger) close()
    else show(annotation)
    return
  }
  const link = event.target.closest('.footnote-ref a, .footnote-backref')
  if (!link || event.metaKey || event.ctrlKey || event.shiftKey) return
  event.preventDefault()
  if (link.matches('.footnote-backref') || event.detail === 0 || matchMedia('(hover:hover)').matches) jump(link)
  else if (trigger === link) close()
  else show(link)
}
function onScroll(event) {
  if (!trigger || !anchorRect || tip.value?.contains(event.target)) return
  // 点击前的滚动事件可能延迟送达。只在锚点实际移动后收起。
  const rect = trigger.getBoundingClientRect()
  if (rect.top !== anchorRect.top || rect.left !== anchorRect.left) close()
}
function outside(event) {
  if (!tip.value?.contains(event.target) && !trigger?.contains(event.target)) close()
}
function escape(event) {
  if (event.key === 'Escape') returnToTrigger()
}
function returnToTrigger() {
  const link = trigger
  close()
  link?.focus({ preventScroll: true })
}

watch(() => props.html, close)
watch(() => props.root, (el, _, cleanup) => {
  if (!el) return
  const controller = new AbortController()
  const { signal } = controller
  el.addEventListener('pointerover', hover, { signal })
  el.addEventListener('pointerout', e => {
    if (!note.value?.author && trigger?.contains(e.target) && e.pointerType === 'mouse') leave()
  }, { signal })
  el.addEventListener('click', click, { signal })
  cleanup(() => controller.abort())
}, { immediate: true })
watch(note, (value, _, cleanup) => {
  if (!value) return
  const controller = new AbortController()
  const { signal } = controller
  document.addEventListener('pointerdown', outside, { signal })
  document.addEventListener('keydown', escape, { signal })
  window.addEventListener('resize', close, { signal })
  window.addEventListener('scroll', onScroll, { capture: true, signal })
  cleanup(() => controller.abort())
})
onBeforeUnmount(close)
</script>

<template>
  <Teleport to="body">
    <aside v-if="note" :id="note.id" ref="tip" class="md-note-preview" :class="{ 'is-author': note.author }" :aria-label="note.author ? '作者批注' : '脚注预览'"
      @pointerenter="stay" @pointerleave="!note.author && leave()">
      <p>{{ note.text }}</p>
      <button v-if="note.author" type="button" @click="returnToTrigger">收起批注</button>
      <button v-else type="button" @click="jump(trigger)">查看脚注 {{ note.number }} ↓</button>
    </aside>
  </Teleport>
</template>
