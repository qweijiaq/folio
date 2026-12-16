<script setup>
import { toast } from '../stores/toast'
import ReadingTools from './ReadingTools.vue'
import { computed, onBeforeUnmount, onMounted, ref, useId } from 'vue'
import { auth } from '../stores/auth'
import Icon from './Icon.vue'

const props = defineProps({
  doc: { type: Object, required: true },
  liked: { type: Boolean, default: false },
  favorited: { type: Boolean, default: false },
  pendingLike: { type: Boolean, default: false },
  pendingFav: { type: Boolean, default: false },
  showMessage: { type: Boolean, default: false }
})

defineEmits(['like', 'favorite'])

const narrow = window.matchMedia(props.doc.kind === 'article' ? '(max-width: 1100px)' : '(max-width: 900px)')
const inline = ref(narrow.matches)
const opened = ref('')
const toolbar = ref(null)
const toolsTrigger = ref(null)
const moreTrigger = ref(null)
const id = useId()
function toggle(section) {
  opened.value = opened.value === section ? '' : section
}
function escape(event) {
  if (!opened.value) return
  event.stopPropagation()
  const button = opened.value === 'tools' ? toolsTrigger : moreTrigger
  opened.value = ''
  button.value?.focus()
}
function outside(event) {
  if (!toolbar.value?.contains(event.target)) opened.value = ''
}
function resize() {
  inline.value = narrow.matches
}
onMounted(() => {
  narrow.addEventListener('change', resize)
  document.addEventListener('pointerdown', outside)
})
onBeforeUnmount(() => {
  narrow.removeEventListener('change', resize)
  document.removeEventListener('pointerdown', outside)
})
function printPage() {
  window.print()
}
async function copyLink() {
  try {
    await navigator.clipboard.writeText(window.location.origin + window.location.pathname)
    toast('链接已复制')
  } catch {
    toast('复制失败，请从地址栏复制链接')
  }
}

const canMessage = computed(() => {
  if (!props.showMessage || !auth.user || !props.doc?.author) return false
  return auth.user.id !== props.doc.author.id
})
</script>

<template>
  <Teleport defer to="#reading-side" :disabled="inline">
  <div ref="toolbar" class="doc-actions sheet-actions" :class="{ 'actions-inline': inline }"
    role="group" aria-label="阅读操作" @keydown.esc="escape">
    <button
      class="action-btn"
      :class="{ active: liked }"
      type="button"
      :aria-pressed="liked"
      :aria-busy="pendingLike || undefined"
      :disabled="pendingLike"
      @click="$emit('like')"
    >
      <Icon name="heart" :size="17" />
      <span class="action-label">{{ liked ? '已点赞' : '点赞' }}</span>
      <span class="action-count" :key="doc.likeCount || 0">{{ doc.likeCount || 0 }}</span>
    </button>
    <button
      class="action-btn"
      :class="{ active: favorited }"
      type="button"
      :aria-pressed="favorited"
      :aria-busy="pendingFav || undefined"
      :disabled="pendingFav"
      @click="$emit('favorite')"
    >
      <Icon name="bookmark" :size="17" />
      <span class="action-label">{{ favorited ? '已收藏' : '收藏' }}</span>
    </button>
    <button ref="toolsTrigger" type="button" class="action-btn" :aria-expanded="opened === 'tools'" :aria-controls="id + '-tools'" @click="toggle('tools')">
      阅读设置
    </button>
    <button ref="moreTrigger" type="button" class="action-btn" :aria-expanded="opened === 'more'" :aria-controls="id + '-more'" @click="toggle('more')">
      更多
    </button>
    <ReadingTools v-show="opened === 'tools'" :id="id + '-tools'" />
    <div v-show="opened === 'more'" :id="id + '-more'" class="more-actions">
      <button class="action-btn" type="button" @click="copyLink">复制链接</button>
      <button class="action-btn" type="button" @click="printPage">打印</button>
      <RouterLink v-if="canMessage" class="action-btn" :to="{ path: '/messages', query: { tab: 'messages', with: doc.author.username } }">
        私信作者
      </RouterLink>
    </div>
  </div>
  </Teleport>
</template>

<style scoped>
.doc-actions.sheet-actions {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  align-items: center;
  gap: var(--space-half);
  margin: 0 0 var(--space-3);
}
.sheet-actions.actions-inline { display: flex; flex-wrap: wrap; gap: var(--space-half); }
.sheet-actions .action-btn { padding: var(--space-1); min-height: var(--space-5); justify-content: center; gap: var(--space-half); }
.sheet-actions .action-btn[aria-expanded=true] { color: var(--accent-strong); background: var(--surface-2); }
.sheet-actions .reading-tools, .more-actions {
  display: flex;
  flex-wrap: wrap;
  grid-column: 1 / -1;
  flex-basis: 100%;
  justify-content: center;
  gap: var(--space-half);
  margin: 0;
  padding-block: var(--space-1);
}
.actions-inline .reading-tools, .actions-inline .more-actions { justify-content: flex-start; }
@media print { .doc-actions.sheet-actions { display: none; } }
</style>
