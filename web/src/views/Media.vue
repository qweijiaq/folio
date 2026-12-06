<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import { toastError } from '../stores/toast'
import { useGuardedAsync } from '../composables/useRequest'
import { usePageMeta } from '../composables/usePageMeta'
import { ASSET_TYPE_ORDER, MEDIA_TYPES, WALLPAPER_RATIOS, filterByMood, isValidAssetType, matchRatio, stickerMoods } from '../utils/media'
import MediaGallery from '../components/MediaGallery.vue'
import MediaLightbox from '../components/MediaLightbox.vue'
import Pagination from '../components/Pagination.vue'
import EmptyState from '../components/EmptyState.vue'
import Icon from '../components/Icon.vue'
import { resourceCrumbs } from '../data/siteMenu'
import PageBreadcrumb from '../components/PageBreadcrumb.vue'
import '../styles/pages/media.css'

// /media 聚合页与 /media/:type 分类页共用这一个视图：
// type 取自路由参数，空则为聚合（服务端返回全部已发布资源）。
const route = useRoute()
const router = useRouter()
const { run: guardedRun } = useGuardedAsync()

const items = ref([])
const total = ref(0)
const loading = ref(true)
const pageSize = 18
const lightboxOpen = ref(false)
const lightboxIndex = ref(0)

const activeType = computed(() => {
  const t = String(route.params.type || '')
  return isValidAssetType(t) ? t : ''
})
const page = computed(() => Math.max(1, Number(route.query.page) || 1))
const activeConfig = computed(() => (activeType.value ? MEDIA_TYPES[activeType.value] : null))
// 面包屑末级跟标题走：/media/image 显示「资源库 / 图片作品集」而不是笼统的「资源库」。
const crumbs = computed(() => {
  const base = resourceCrumbs('/media')
  if (!activeConfig.value) return base
  return [...base.slice(0, 2), { label: activeConfig.value.label }]
})

const typeChips = computed(() =>
  ASSET_TYPE_ORDER.map((type) => ({ type, ...MEDIA_TYPES[type] }))
)

// 壁纸比例筛选：后端返回全部，前端按宽高比过滤（容差比较，见 matchRatio）。
const ratioFilter = ref(String(route.query.ratio || ''))
const showRatioFilter = computed(() => activeType.value === 'wallpaper')

// 表情包按情绪标签筛选（tags）。
const moodFilter = ref(String(route.query.mood || ''))
const showMoodFilter = computed(() => activeType.value === 'sticker')
const moods = computed(() => (showMoodFilter.value ? stickerMoods(items.value) : []))

const displayedItems = computed(() => {
  let result = items.value
  if (showMoodFilter.value && moodFilter.value) {
    result = filterByMood(result, moodFilter.value)
  }
  if (showRatioFilter.value && ratioFilter.value) {
    const target = WALLPAPER_RATIOS.find((r) => r.key === ratioFilter.value)
    if (target) result = result.filter((item) => matchRatio(item.width, item.height, target.value))
  }
  return result
})

function setRatio(key) {
  ratioFilter.value = key
  const query = { ...route.query }
  if (key) query.ratio = key
  else delete query.ratio
  router.replace({ query })
}

function setMood(key) {
  moodFilter.value = key
  const query = { ...route.query }
  if (key) query.mood = key
  else delete query.mood
  router.replace({ query })
}

usePageMeta(() => ({
  title: activeConfig.value ? activeConfig.value.label : '资源库',
  description: '图片、摄影、视频、音频、幻灯片与可下载资料，都收在这里。',
  image: '/api/art/cover.png?seed=site-media&kind=site',
  url: activeType.value ? `/media/${activeType.value}` : '/media'
}))

async function load() {
  loading.value = true
  const { stale, value, error } = await guardedRun(({ signal }) =>
    api.get('/media', { type: activeType.value || undefined, page: page.value, pageSize }, { signal })
  )
  if (stale) return
  loading.value = false
  if (error) return toastError(error)
  items.value = value.items || []
  total.value = value.total || 0
}

function selectType(type) {
  if (type === activeType.value) return
  if (type) router.push({ name: 'media-type', params: { type } })
  else router.push({ name: 'media' })
}

function changePage(p) {
  router.replace({ query: { ...route.query, page: String(p) } })
  window.scrollTo({ top: 0, behavior: 'smooth' })
}

function openLightbox(index) {
  lightboxIndex.value = index
  lightboxOpen.value = true
}

watch(() => [activeType.value, page.value], load, { immediate: true })
</script>

<template>
  <div class="page list-page media-page">
    <header class="page-hero container">
      <PageBreadcrumb :items="crumbs" />
      <span class="eyebrow">资源库</span>
      <div class="page-hero-row">
        <div>
          <h1>{{ activeConfig ? activeConfig.label : '资源库' }}</h1>
          <p class="page-lede">图片、摄影、视频、音频、幻灯片与可下载资料，都收在这里。</p>
        </div>
        <span class="page-count">{{ total }} 项</span>
      </div>
    </header>

    <div class="container">
      <div class="media-filter" role="tablist" aria-label="资源分类">
        <button
          type="button"
          class="media-chip"
          :class="{ 'media-chip--active': !activeType }"
          role="tab"
          :aria-selected="!activeType"
          @click="selectType('')"
        >
          全部
        </button>
        <button
          v-for="chip in typeChips"
          :key="chip.type"
          type="button"
          class="media-chip"
          :class="{ 'media-chip--active': activeType === chip.type }"
          role="tab"
          :aria-selected="activeType === chip.type"
          @click="selectType(chip.type)"
        >
          <Icon :name="chip.icon" :size="14" />
          {{ chip.label }}
        </button>
      </div>

      <div v-if="loading" class="media-loading">正在加载…</div>
      <template v-else>
        <div v-if="showRatioFilter" class="media-ratio-filter" role="group" aria-label="按比例筛选壁纸">
          <button type="button" class="media-chip" :class="{ 'media-chip--active': !ratioFilter }" @click="setRatio('')">全部比例</button>
          <button
            v-for="ratio in WALLPAPER_RATIOS"
            :key="ratio.key"
            type="button"
            class="media-chip"
            :class="{ 'media-chip--active': ratioFilter === ratio.key }"
            @click="setRatio(ratio.key)"
          >
            {{ ratio.label }}
          </button>
        </div>

        <div v-if="showMoodFilter && moods.length" class="media-ratio-filter" role="group" aria-label="按情绪筛选表情">
          <button type="button" class="media-chip" :class="{ 'media-chip--active': !moodFilter }" @click="setMood('')">全部</button>
          <button
            v-for="mood in moods"
            :key="mood"
            type="button"
            class="media-chip"
            :class="{ 'media-chip--active': moodFilter === mood }"
            @click="setMood(mood)"
          >
            {{ mood }}
          </button>
        </div>

        <EmptyState
          v-if="!displayedItems.length"
          icon="image"
          :title="activeConfig ? `${activeConfig.label}还在整理` : '资源库还在整理'"
          description="图片、摄影、视频与可下载资料会陆续收到这里。想看什么，或者想让我先补哪一类？"
        >
          <!-- 空页不是死胡同：给访客一条「现在能去哪」和一条「能说上话」的路。 -->
          <div class="media-empty-actions">
            <RouterLink to="/articles" class="btn btn-primary btn-sm">先去读文章</RouterLink>
            <RouterLink to="/shouts" class="btn btn-ghost btn-sm">留言告诉我想看什么</RouterLink>
          </div>
        </EmptyState>
        <template v-else>
          <MediaGallery :items="displayedItems" :type="activeType" @open="openLightbox" />
          <Pagination :page="page" :total="total" :page-size="pageSize" @change="changePage" />
        </template>
      </template>
    </div>

    <MediaLightbox
      v-model:index="lightboxIndex"
      :items="items"
      :open="lightboxOpen"
      @close="lightboxOpen = false"
    />
  </div>
</template>
