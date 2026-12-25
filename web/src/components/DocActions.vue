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
    <RouterLink v-if="canMessage" class="action-btn message-author" aria-label="私信作者" :to="{ path: '/messages', query: { tab: 'messages', with: doc.author.username } }">
      <Icon name="message" :size="16" /><span class="action-label">私信</span>
    </RouterLink>
    <ReadingTools />
  </div>
  </Teleport>
</template>

<style scoped>
.doc-actions.sheet-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-half);
  margin: 0;
}
.sheet-actions .action-btn {
  flex: none;
  min-width: var(--space-5);
  min-height: var(--space-5);
  padding: var(--space-half);
  gap: var(--space-half);
  justify-content: center;
  font-size: var(--fs-meta);
}
.sheet-actions:not(.actions-inline) .action-btn:first-child .action-label { min-width: 3em; text-align: center; }
.sheet-actions .action-count { min-width: 1ch; }
.sheet-actions .reading-tools {
  flex: 1 0 100%;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  margin: 0;
  gap: var(--space-half);
}
.sheet-actions:not(.actions-inline) {
  justify-content: space-evenly;
  padding-top: var(--space-compact);
  border-top: var(--rule);
}
.sheet-actions.actions-inline {
  margin-bottom: var(--space-3);
  column-gap: var(--space-compact);
}
.actions-inline .reading-tools { flex: none; margin-left: auto; }
@media (max-width: 520px) {
  .sheet-actions.actions-inline { column-gap: var(--space-half); }
  .actions-inline .action-label { position: absolute; clip-path: inset(50%); white-space: nowrap; }
}
@media (max-width: 360px) {
  .actions-inline .action-btn { min-width: var(--size-icon-btn); }
  .actions-inline .reading-tools :deep(button) { padding-inline: var(--space-half); }
}
@media print { .doc-actions.sheet-actions { display: none; } }
</style>
