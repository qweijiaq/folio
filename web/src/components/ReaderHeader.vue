<script setup>
import { computed, ref } from 'vue'
import { auth } from '../stores/auth'
import { formatNumber, readingTime, shortDate } from '../utils/format'
import UserAvatar from './UserAvatar.vue'
import Icon from './Icon.vue'

const props = defineProps({
  doc: { type: Object, required: true },
  guide: Object,
  isPrivate: Boolean
})
const article = computed(() => props.doc.kind === 'article')
const expanded = ref(false)
const duration = computed(() => {
  const minutes = readingTime(props.doc.content)
  if (minutes < 120) return `${minutes} 分钟`
  const rest = minutes % 60
  return `${Math.floor(minutes / 60)} 小时` + (rest ? ` ${rest} 分` : '')
})
const date = computed(() => article.value ? props.doc.publishedAt || props.doc.createdAt : props.doc.updatedAt)
const canEdit = computed(() =>
  auth.user && (props.doc.author.id === auth.user.id || auth.user.role === 'admin')
)
</script>

<template>
  <header class="reader-head" :class="article ? 'article-head' : 'docs-article-head'">
    <div v-if="guide" class="book-kicker">
      <slot />
      <button v-if="doc.abstract || guide.variant" type="button" class="book-summary-toggle"
        aria-controls="book-summary" :aria-expanded="expanded" @click="expanded = !expanded">
        {{ expanded ? '收起摘要' : '内容摘要' }}<Icon name="chevronDown" :size="14" />
      </button>
    </div>
    <slot v-else />
    <h1 v-if="guide" class="book-title"><span>{{ guide.title }}</span><span>{{ guide.subtitle }}</span></h1>
    <h1 v-else>{{ doc.title }}</h1>
    <p v-if="doc.abstract && !guide" class="article-abstract">{{ doc.abstract }}</p>
    <div class="article-byline">
      <div class="byline-identity">
        <RouterLink :to="'/u/' + doc.author.username" class="byline-author">
          <UserAvatar :username="doc.author.username" :nickname="doc.author.nickname" :size="24" />
          {{ doc.author.nickname }}
        </RouterLink>
        <time :datetime="date" :title="article ? undefined : shortDate(doc.createdAt) + ' 创建'">
          {{ shortDate(date) }}{{ article ? '' : ' 更新' }}
        </time>
        <RouterLink v-if="article && doc.category" :to="{ name: 'articles', query: { category: String(doc.category.id) } }">
          {{ doc.category.name }}
        </RouterLink>
        <span v-if="isPrivate" class="private-kicker"><Icon name="lock" :size="13" /> 私密</span>
      </div>
      <div class="byline-meta">
        <span><Icon name="clock" :size="14" /> {{ duration }}</span>
        <span><Icon name="eye" :size="14" /> {{ formatNumber(doc.viewCount) }}</span>
        <RouterLink v-if="auth.user" :to="{ name: 'ask', query: { doc: doc.id } }"><Icon name="spark" :size="14" /> 问这篇</RouterLink>
        <RouterLink v-if="canEdit" :to="'/write/' + doc.id"><Icon name="edit" :size="14" /> 编辑</RouterLink>
      </div>
    </div>
    <div v-if="guide && (doc.abstract || guide.variant)" v-show="expanded" id="book-summary" class="article-abstract">
      <p v-if="guide.variant">{{ guide.variant }}</p>
      <p v-if="doc.abstract">{{ doc.abstract }}</p>
    </div>
  </header>
</template>
