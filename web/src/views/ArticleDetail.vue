<script setup>
import { useArticleSequence } from '../composables/useArticleSequence'
import { readingGuide } from '../utils/readingGuide'
import ChapterOutline from '../components/ChapterOutline.vue'
import SeriesEntries from '../components/SeriesEntries.vue'
import { pageData } from '../router/pageData'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { auth } from '../stores/auth'
import { toastError } from '../stores/toast'
import ReaderHeader from '../components/ReaderHeader.vue'
import MarkdownView from '../components/MarkdownView.vue'
import CommentSection from '../components/CommentSection.vue'
import ArticleAnnotations from '../components/ArticleAnnotations.vue'
import ArticleSkeleton from '../components/ArticleSkeleton.vue'
import TagOverflow from '../components/TagOverflow.vue'
import TagPill from '../components/TagPill.vue'
import AttachmentList from '../components/AttachmentList.vue'
import EmptyState from '../components/EmptyState.vue'
import Icon from '../components/Icon.vue'
import ReadingBar from '../components/ReadingBar.vue'
import TocDrawer from '../components/TocDrawer.vue'
import DocActions from '../components/DocActions.vue'
import { useReadingProgress } from '../composables/useReadingProgress'
import { useReadingTemperature } from '../composables/useReadingTemperature'
import { usePageMeta } from '../composables/usePageMeta'
import { useDocInteractions } from '../composables/useDocInteractions'
import { kindDetailPath } from '../utils/kinds'
import '../styles/pages/articles.css'
import '../styles/pages/reading-guide.css'
import '../styles/pages/site-misc.css'
import '../styles/pages/docs.css'

const route = useRoute()
const router = useRouter()

const doc = ref(null)
const guide = computed(() => readingGuide(doc.value))
const toc = ref([])
const seriesTotal = ref(0)
// 作者页边批注（来自正文 ^^[…] 语法），渲染到右侧栏。
const annotations = ref([])
const tocPanel = ref(null)
const drawer = ref(null)
const wideScreen = window.matchMedia('(min-width: 1241px)')
const wide = ref(wideScreen.matches)
function resizeRail() { wide.value = wideScreen.matches }
onMounted(() => wideScreen.addEventListener('change', resizeRail))
onBeforeUnmount(() => wideScreen.removeEventListener('change', resizeRail))
const loading = ref(true)
const notFound = ref(false)
const { progress, activeId, refresh: refreshReading } = useReadingProgress(toc)
const { level: temperatureLevel } = useReadingTemperature(progress)

const articleToc = computed(() => toc.value.filter((item) => item.level <= 3))
const longOutline = computed(() => articleToc.value.length > 18)

// 三栏优先留给批注，窄屏或有批注时从题头和目录切换篇目。
const showSeries = computed(() =>
  wide.value && !guide.value && doc.value?.series && doc.value.status !== 'draft' && !annotations.value.length
)
const {
  seriesItems, seriesError, hasSeriesRail, inSeries, position, count,
  prevArticle, nextArticle, pager, loadSeries
} = useArticleSequence(doc, seriesTotal, showSeries)
// 旧合集的顺序可能全为 0，应用公开目录的真实位置。
watch(inSeries, visible => { if (visible && guide.value) loadSeries() }, { flush: 'post' })
const listTarget = route.meta.articleList || '/articles'

// 仅移动目录自身的滚动条，避免滚动长文时把正文拉回页顶。
watch(activeId, () => {
  const panel = tocPanel.value
  const active = panel?.querySelector('[aria-current="location"]')
  if (!active || !panel.clientHeight) return
  const box = panel.getBoundingClientRect()
  const row = active.getBoundingClientRect()
  if (row.top < box.top || row.bottom > box.bottom) {
    panel.scrollTop += row.top - box.top - panel.clientHeight / 3
  }
}, { flush: 'post' })

usePageMeta(() => {
  const current = doc.value
  // 找不到/加载失败：不写 canonical 也不让爬虫收录。自指 canonical 会把死链
  // 固化成规范地址，正是软 404 的毒点；服务端已同步返回 404 状态码。
  if (!current) return { title: notFound.value ? '文章不存在' : '文章', description: '知微文章', image: '/api/art/cover.png?seed=articles&kind=site', noindex: true }
  const image = `/api/art/cover.png?seed=doc-${current.id}&kind=article`
  return {
    title: current.title,
    description: current.abstract || '',
    image,
    type: 'article',
    url: `/articles/${current.id}`,
    published: current.publishedAt || current.createdAt,
    modified: current.updatedAt,
    section: current.category?.name || '',
    tags: current.tags || [],
    jsonLd: {
      '@context': 'https://schema.org',
      '@type': 'BlogPosting',
      headline: current.title,
      description: current.abstract || '',
      datePublished: current.publishedAt || current.createdAt,
      dateModified: current.updatedAt,
      image: new URL(image, window.location.origin).href,
      mainEntityOfPage: `${window.location.origin}/articles/${current.id}`,
      author: {
        '@type': 'Person',
        name: current.author?.nickname,
        url: `${window.location.origin}/u/${current.author?.username}`
      },
      ...(current.category ? { articleSection: current.category.name } : {}),
      ...(current.tags?.length ? { keywords: current.tags.join(',') } : {})
    }
  }
})

// load 加载文章详情及交互状态。
async function load() {
  loading.value = true
  notFound.value = false
  try {
    const data = await pageData(route)
    // 访问边界：/articles/:id 只服务 article。文档去 /docs/:id，问答
    // 没有单篇页，回到各自列表——此前非 article 会被文章样式渲染并写进浏览记录。
    if (data.doc.kind !== 'article') {
      router.replace(kindDetailPath(data.doc.kind, data.doc.id))
      return
    }
    doc.value = data.doc
    seriesTotal.value = data.seriesTotal || 0
    setInteractions(data)
  } catch (err) {
    if (err.status === 404) notFound.value = true
    else toastError(err)
  } finally {
    loading.value = false
    nextTick(refreshReading)
  }
}

// requireLogin 在未登录时提示并跳转登录页。
function requireLogin() {
  if (auth.user) return true
  router.push({ path: '/login', query: { redirect: route.fullPath } })
  return false
}

const { liked, favorited, pendingLike, pendingFav, setInteractions, toggleLike, toggleFavorite } =
  useDocInteractions(doc, { requireLogin })

onMounted(load)
</script>

<template>
  <div class="page article-page">
    <ReadingBar v-if="doc && !loading" :progress="progress" :level="temperatureLevel" />
    <TocDrawer v-if="doc && (articleToc.length || inSeries)" ref="drawer"
      :items="articleToc" :grouped="longOutline" :active-id="activeId" :has-series="inSeries && !hasSeriesRail" @series="loadSeries">
      <template #series="{ close }">
        <nav class="drawer-series" aria-label="合集篇目">
          <RouterLink :to="'/series/' + doc.series.id" class="series-rail-heading" @click="close">
            <span>{{ doc.series.title }}</span><span v-if="position">{{ position }} / {{ count }}</span>
          </RouterLink>
          <SeriesEntries v-if="seriesItems" :items="seriesItems" :current="doc.id" @click="close" />
          <button v-else-if="seriesError" type="button" class="btn btn-ghost" @click="loadSeries">重新加载篇目</button>
          <span v-else role="status">正在加载篇目…</span>
        </nav>
      </template>
    </TocDrawer>
    <ArticleSkeleton v-if="loading" />

    <div v-else-if="notFound" class="container page-loading">
      <EmptyState icon="info" title="这篇文章不存在" description="它可能被删除，或者还是一个没有公开的草稿。">
        <RouterLink :to="listTarget" class="btn btn-ghost btn-sm">返回文章列表</RouterLink>
      </EmptyState>
    </div>

    <div v-else-if="!doc" class="container page-loading">
      <button class="btn btn-ghost" type="button" @click="load">重新加载文章</button>
    </div>

    <article v-else class="container article-container" :class="{ 'book-reader': guide }">
      <nav v-if="hasSeriesRail" class="series-rail" aria-label="合集篇目">
        <RouterLink class="series-rail-heading" :to="`/series/${doc.series.id}`">
          <span>{{ doc.series.title }}</span>
          <span v-if="position && count">{{ position }} / {{ count }}</span>
        </RouterLink>
        <SeriesEntries v-if="seriesItems" :items="seriesItems" :current="doc.id" />
      </nav>
      <div v-if="doc.status === 'draft'" class="draft-banner">
        <Icon name="info" :size="16" />
        这是草稿，只有你能看到。发布后才会计入文章列表。
      </div>

      <ReaderHeader :doc="doc" :guide="guide">
        <div v-if="doc.series && !hasSeriesRail" class="article-series-note">
          <RouterLink :to="'/series/' + doc.series.id">{{ doc.series.title }}</RouterLink>
          <button v-if="inSeries" type="button" aria-label="打开合集篇目" aria-haspopup="dialog"
            :aria-expanded="!!drawer?.open && drawer.seriesView" @click="drawer.openSeries()">
            <span v-if="position">第 {{ position }} / {{ count }} 篇</span>
            <span v-else>全部 {{ count }} 篇</span>
            <Icon name="chevronDown" :size="14" />
          </button>
          <span v-else-if="position">第 {{ position }} 篇</span>
        </div>
      </ReaderHeader>

      <div class="article-layout" :class="{ 'has-annotations': annotations.length }">
        <div class="article-body">
          <div class="prose-sheet">
            <DocActions
              :doc="doc"
              :liked="liked"
              :favorited="favorited"
              :pending-like="pendingLike"
              :pending-fav="pendingFav"
              show-message
              @like="toggleLike"
              @favorite="toggleFavorite"
            />

            <MarkdownView
              article-notes
              :bibliography="!!guide"
              :source="guide?.source ?? doc.content"
              @toc="toc = $event"
              @annotations="annotations = $event"
            />

            <div v-if="doc.tags?.length" class="article-tags">
              <Icon name="tag" :size="15" />
              <TagOverflow :key="doc.id" v-slot="{ item }" :tags="doc.tags" expandable>
                <TagPill :name="item.label" :title="item.label" />
              </TagOverflow>
            </div>

            <AttachmentList :attachments="doc.attachments || []" />
          </div>

          <nav v-if="prevArticle || nextArticle || (inSeries && !seriesItems)" ref="pager"
            class="docs-pager article-pager" :aria-busy="inSeries && !seriesItems && !seriesError" :aria-label="inSeries ? '合集内翻页' : '文章翻页'">
            <button v-if="seriesError" type="button" class="btn btn-ghost" @click="loadSeries">重新加载篇目</button>
            <RouterLink v-if="prevArticle" :to="`/articles/${prevArticle.id}`" class="pager-link">
              <span class="pager-label"><Icon name="arrowLeft" :size="14" /> 上一篇</span>
              <strong>{{ prevArticle.title }}</strong>
            </RouterLink>
            <RouterLink v-if="nextArticle" :to="`/articles/${nextArticle.id}`" class="pager-link pager-link--right">
              <span class="pager-label">下一篇 <Icon name="arrowRight" :size="14" /></span>
              <strong>{{ nextArticle.title }}</strong>
            </RouterLink>
          </nav>

          <div class="article-back-row">
            <RouterLink :to="listTarget" class="text-link article-back">
              <Icon name="list" :size="14" /> 返回文章列表
            </RouterLink>
          </div>

          <CommentSection :doc-id="doc.id" :open="doc.openComment !== false" @count="doc.commentCount = $event" />
        </div>

        <ArticleAnnotations :notes="annotations" />

        <aside class="article-aside">
          <ChapterOutline v-if="longOutline" :items="articleToc" :active-id="activeId" />
          <div v-else-if="articleToc.length" ref="tocPanel" class="aside-toc">
            <h4>本页目录</h4>
            <nav class="toc" aria-label="本篇目录">
              <a
                v-for="item in articleToc"
                :key="item.id"
                :href="`#${item.id}`"
                :class="[`toc-level-${item.level}`, { active: activeId === item.id }]"
                :aria-current="activeId === item.id ? 'location' : undefined"
              >
                {{ item.text }}
              </a>
            </nav>
          </div>
          <div id="reading-side"></div>
        </aside>
      </div>
    </article>
  </div>
</template>
