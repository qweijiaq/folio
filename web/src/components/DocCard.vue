<script setup>
import { computed } from 'vue'
import UserAvatar from './UserAvatar.vue'
import HighlightText from './HighlightText.vue'
import { kindDetailPath } from '../utils/kinds'
import { dateTimeShort, formatNumber, timeAgo } from '../utils/format'

const props = defineProps({
  doc: { type: Object, required: true },
  variant: { type: String, default: 'grid' },
  highlight: { type: String, default: '' }
})

const href = computed(() => props.doc.kind === 'faq'
  ? { name: 'search', query: { q: props.doc.title } }
  : kindDetailPath(props.doc.kind, props.doc.id))
const stamp = computed(() => props.doc.publishedAt || props.doc.createdAt)
</script>

<template>
  <RouterLink :to="href" class="doc-card" :class="`doc-card--${variant}`">
    <div class="doc-card-body">
      <div class="doc-card-head">
        <span v-if="doc.category" class="doc-category">{{ doc.category.name }}</span>
        <span v-else class="doc-category doc-category--quiet">{{ doc.kind === 'doc' ? '文档' : '文章' }}</span>
        <time class="doc-card-date" :datetime="stamp || undefined" :title="dateTimeShort(stamp) || undefined">{{ timeAgo(stamp) }}</time>
      </div>
      <h3 class="doc-card-title"><HighlightText :text="doc.title" :query="highlight" /></h3>
      <p v-if="doc.abstract" class="doc-card-abstract"><HighlightText :text="doc.abstract" :query="highlight" /></p>
      <div class="doc-card-meta">
        <span class="doc-card-author">
          <UserAvatar :username="doc.author?.username" :nickname="doc.author?.nickname" :size="20" />
          <span class="author">{{ doc.author?.nickname }}</span>
        </span>
        <span class="doc-card-stats">
          <span>{{ formatNumber(doc.viewCount) }} 阅读</span>
          <template v-if="doc.commentCount">
            <span class="meta-dot">·</span>
            <span>{{ doc.commentCount }} 评论</span>
          </template>
        </span>
      </div>
    </div>
  </RouterLink>
</template>
