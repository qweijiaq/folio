<script setup>
// 外链作品墙：人生轨迹（trajectory）与影音观止（watch）共用这一个视图。
// 每张卡指向站外的图解长文 / 精读报告（托管在七牛），folio 只负责陈列与跳转。
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { api } from '../api/client'
import { toastError } from '../stores/toast'
import EmptyState from '../components/EmptyState.vue'
import Icon from '../components/Icon.vue'
import TagOverflow from '../components/TagOverflow.vue'
import { usePageMeta } from '../composables/usePageMeta'
import '../styles/pages/site-misc.css'

// 每个频道的中文标题、导语、空态与卡片按钮文案。两页只差这一份配置。
const CHANNELS = {
  trajectory: {
    label: '人生轨迹',
    eyebrow: '轨迹',
    title: '一个人的时间切片',
    lede: '把一段人生摊在时间轴上：重要的选择、转折与之后的回声，画成可以慢慢读的图解长文。',
    empty: '轨迹还在整理中，之后会陆续放出。',
    cta: '打开图解长文',
    crumb: '人生轨迹'
  },
  watch: {
    label: '影音观止',
    eyebrow: '观止',
    title: '把片子读到尽处',
    lede: '一段访谈、一部纪录片、一期播客，被拆成可扫读的精读报告：观点、脉络、值得停下来的地方。',
    empty: '影音精读还在整理中，之后会陆续放出。',
    cta: '阅读精读报告',
    crumb: '影音观止'
  }
}

const route = useRoute()
// 频道取自路由 name（trajectory / watch），与 header 的入口一一对应。
const channel = computed(() => (route.name === 'watch' ? 'watch' : 'trajectory'))
const config = computed(() => CHANNELS[channel.value])

usePageMeta(() => ({
  title: config.value.label,
  description: config.value.lede,
  image: '/api/art/cover.png?seed=site-' + channel.value + '&kind=site',
  url: '/' + channel.value,
  jsonLd: {
    '@context': 'https://schema.org',
    '@type': 'CollectionPage',
    name: '知微 · ' + config.value.label,
    description: config.value.lede,
    url: window.location.origin + '/' + channel.value
  }
}))

const items = ref([])
const loading = ref(true)
// 标签筛选：从返回结果里聚合出现过的标签，点选后只留带有该标签的作品。
const activeTag = ref('')
const tagsExpanded = ref(false)
const TAG_FOLD_LIMIT = 8
const allTags = computed(() => {
  const counts = new Map()
  for (const w of items.value) {
    for (const t of w.tags || []) counts.set(t, (counts.get(t) || 0) + 1)
  }
  return [...counts.entries()].map(([name, count]) => ({ name, count })).sort((a, b) => b.count - a.count)
})
const visibleAllTags = computed(() =>
  tagsExpanded.value || allTags.value.length <= TAG_FOLD_LIMIT ? allTags.value : allTags.value.slice(0, TAG_FOLD_LIMIT)
)
const hiddenTagCount = computed(() => Math.max(0, allTags.value.length - visibleAllTags.value.length))
const visibleItems = computed(() => {
  if (!activeTag.value) return items.value
  return items.value.filter((w) => (w.tags || []).includes(activeTag.value))
})

function shortDate(value) {
  if (!value) return ''
  const d = new Date(value)
  if (Number.isNaN(d.getTime())) return ''
  return `${d.getFullYear()}.${String(d.getMonth() + 1).padStart(2, '0')}`
}

async function load() {
  loading.value = true
  try {
    const data = await api.get('/works', { channel: channel.value })
    items.value = data.items || []
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="page works-page">
    <header class="page-hero container">
      <div class="page-hero-row">
        <div>
          <h1>{{ config.label }}</h1>
        </div>
        <span class="page-count">{{ items.length }} 篇</span>
      </div>
    </header>

    <div class="container">
      <div v-if="allTags.length" class="works-tag-bar">
        <button type="button" class="tag" :class="{ 'tag--active': !activeTag }" @click="activeTag = ''">全部</button>
        <button
          v-for="t in visibleAllTags"
          :key="t.name"
          type="button"
          class="tag"
          :class="{ 'tag--active': activeTag === t.name }"
          @click="activeTag = activeTag === t.name ? '' : t.name"
        >
          {{ t.name }} <span class="tag-count">{{ t.count }}</span>
        </button>
        <button v-if="hiddenTagCount > 0" type="button" class="tag tag--more" @click="tagsExpanded = true">
          +{{ hiddenTagCount }}
        </button>
      </div>
      <p v-if="loading" class="muted loading-line">正在整理…</p>
      <EmptyState
        v-else-if="!items.length"
        :icon="channel === 'watch' ? 'message' : 'clock'"
        :title="channel === 'watch' ? '影音观止还在整理' : '人生轨迹还在整理'"
        :description="config.empty"
      >
        <RouterLink to="/articles" class="btn btn-primary btn-sm">先去读文章</RouterLink>
      </EmptyState>

      <div v-else class="project-grid works-grid">
        <a
          v-for="(work, index) in visibleItems"
          :key="work.id"
          class="project-card work-card"
          :href="work.sourceURL"
          target="_blank"
          rel="noopener noreferrer"
        >
          <div class="project-cover">
            <img
              v-if="work.coverURL"
              :src="work.coverURL"
              :alt="`${work.title} 封面`"
              loading="lazy"
            />
            <div v-else class="project-fallback">
              <span class="project-index">{{ String(index + 1).padStart(2, '0') }}</span>
              <span class="project-cover-line" />
              <span class="project-cover-note">{{ channel === 'watch' ? 'WATCH' : 'TRAJECTORY' }}</span>
            </div>
          </div>

          <div class="project-body">
            <header class="project-head">
              <h3>{{ work.title }}</h3>
              <span v-if="work.publishedAt" class="project-number work-date">{{ shortDate(work.publishedAt) }}</span>
            </header>

            <p v-if="work.summary" class="work-summary">{{ work.summary }}</p>

            <TagOverflow v-if="work.tags?.length" class="work-tags" :tags="work.tags" :max="3" />

            <footer class="project-links">
              <span v-if="work.origin" class="work-origin">{{ work.origin }}</span>
              <span class="btn btn-ghost btn-sm work-open">
                {{ config.cta }}
                <Icon name="arrowRight" :size="14" />
              </span>
            </footer>
          </div>
        </a>
      </div>
    </div>
  </div>
</template>
