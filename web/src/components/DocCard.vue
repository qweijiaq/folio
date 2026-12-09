<script setup>
import { computed } from 'vue'
import UserAvatar from './UserAvatar.vue'
import Icon from './Icon.vue'
import HighlightText from './HighlightText.vue'
import { shortDate, formatNumber } from '../utils/format'

const props = defineProps({
  doc: { type: Object, required: true },
  variant: { type: String, default: 'grid' },
  highlight: { type: String, default: '' }
})

const href = computed(() => `/${props.doc.kind === 'doc' ? 'docs' : 'articles'}/${props.doc.id}`)
</script>

<template>
  <RouterLink :to="href" class="doc-card" :class="`doc-card--${variant}`">
    <div class="doc-card-body">
      <h3 class="doc-card-title"><HighlightText :text="doc.title" :query="highlight" /></h3>
      <p v-if="doc.abstract" class="doc-card-abstract"><HighlightText :text="doc.abstract" :query="highlight" /></p>
      <div class="doc-card-meta">
        <UserAvatar :username="doc.author?.username" :nickname="doc.author?.nickname" :size="22" />
        <span class="author">{{ doc.author?.nickname }}</span>
        <span v-if="doc.category" class="doc-category">{{ doc.category.name }}</span>
        <span class="meta-dot">·</span>
        <span>{{ shortDate(doc.publishedAt || doc.createdAt) }}</span>
        <span class="meta-dot">·</span>
        <span>{{ formatNumber(doc.viewCount) }} 阅读</span>
        <span v-if="doc.commentCount" class="meta-dot">·</span>
        <span v-if="doc.commentCount">{{ doc.commentCount }} 评论</span>
      </div>
    </div>
  </RouterLink>
</template>
