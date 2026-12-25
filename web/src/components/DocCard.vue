<script setup>
import { computed } from 'vue'
import HighlightText from './HighlightText.vue'
import { kindDetailPath } from '../utils/kinds'
import { dateTimeShort, formatNumber, timeAgo } from '../utils/format'

const props = defineProps({
  doc: { type: Object, required: true },
  hideAuthor: Boolean,
  highlight: { type: String, default: '' }
})

const href = computed(() => kindDetailPath(props.doc.kind, props.doc.id))
const stamp = computed(() => props.doc.publishedAt || props.doc.createdAt)
</script>

<template>
  <RouterLink :to="href" class="doc-card">
    <div class="doc-card-body">
      <h2 class="doc-card-title"><HighlightText :text="doc.title" :query="highlight" /></h2>
      <p v-if="doc.abstract" class="doc-card-abstract"><HighlightText :text="doc.abstract" :query="highlight" /></p>
      <div class="doc-card-meta">
        <span v-if="doc.category || doc.kind === 'doc'" class="doc-category">{{ doc.category?.name || '文档' }}</span>
        <span v-if="!hideAuthor && doc.author?.nickname" class="author">{{ doc.author.nickname }}</span>
        <span>{{ formatNumber(doc.viewCount) }} 阅读</span>
        <span v-if="doc.commentCount">{{ doc.commentCount }} 评论</span>
      </div>
      <time class="doc-card-date" :datetime="stamp || undefined" :title="dateTimeShort(stamp) || undefined">{{ timeAgo(stamp) }}</time>
    </div>
  </RouterLink>
</template>
