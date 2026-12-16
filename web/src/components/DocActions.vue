<script setup>
import ReadingTools from './ReadingTools.vue'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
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
function resize() {
  inline.value = narrow.matches
}
onMounted(() => {
  narrow.addEventListener('change', resize)
})
onBeforeUnmount(() => {
  narrow.removeEventListener('change', resize)
})

const canMessage = computed(() => {
  if (!props.showMessage || !auth.user || !props.doc?.author) return false
  return auth.user.id !== props.doc.author.id
})
</script>

<template>
  <Teleport defer to="#reading-side" :disabled="inline">
  <div class="doc-actions sheet-actions" :class="{ 'actions-inline': inline }"
    role="group" aria-label="阅读操作">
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
    <RouterLink v-if="canMessage" class="action-btn action-btn--full" :to="{ path: '/messages', query: { tab: 'messages', with: doc.author.username } }">
      私信作者
    </RouterLink>
    <ReadingTools />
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
.sheet-actions.actions-inline { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-half); }
.sheet-actions .action-btn { padding: var(--space-1); min-height: var(--space-5); justify-content: center; gap: var(--space-half); }
.sheet-actions .action-btn--full { grid-column: 1 / -1; }
.sheet-actions .reading-tools {
  display: flex;
  flex-wrap: wrap;
  grid-column: 1 / -1;
  justify-content: space-between;
  gap: var(--space-half);
  margin: 0;
  padding: var(--space-1) 0 0;
  border-top: var(--line-width) solid var(--line);
}
.actions-inline .reading-tools {
  flex-basis: auto;
  justify-content: flex-start;
  padding-top: 0;
  border-top: 0;
}
@media print { .doc-actions.sheet-actions { display: none; } }
</style>
