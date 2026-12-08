<script setup>
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import { auth } from '../stores/auth'
import { toast, toastError } from '../stores/toast'
import CoverImage from '../components/CoverImage.vue'
import UserAvatar from '../components/UserAvatar.vue'
import TranslateToggle from '../components/TranslateToggle.vue'
import LiveDocAsk from '../components/LiveDocAsk.vue'
import CommentSection from '../components/CommentSection.vue'
import Backlinks from '../components/Backlinks.vue'
import DocTimeline from '../components/DocTimeline.vue'
import ReadingTools from '../components/ReadingTools.vue'
import ArticleAnnotations from '../components/ArticleAnnotations.vue'
import ArticleSkeleton from '../components/ArticleSkeleton.vue'
import TagPill from '../components/TagPill.vue'
import AttachmentList from '../components/AttachmentList.vue'
import EmptyState from '../components/EmptyState.vue'
import Icon from '../components/Icon.vue'
import ReadingBar from '../components/ReadingBar.vue'
import { usePresence, presenceLabel } from '../composables/usePresence'
import TocDrawer from '../components/TocDrawer.vue'
import ShareCard from '../components/ShareCard.vue'
import DocActions from '../components/DocActions.vue'
import ErrataNotice from '../components/ErrataNotice.vue'
import { useReadingProgress } from '../composables/useReadingProgress'
import { useReadingTemperature } from '../composables/useReadingTemperature'
import { useReadingLayout } from '../composables/useReadingLayout'
import { usePageMeta } from '../composables/usePageMeta'
import { recordVisit } from '../composables/useRecentVisits'
import { useDocInteractions } from '../composables/useDocInteractions'
import { guardBusy } from '../composables/useRequest'
import { formatDate, formatNumber, readingTime, shortDate } from '../utils/format'
import { kindDetailPath } from '../utils/kinds'
import '../styles/pages/articles.css'
import '../styles/pages/site-misc.css'
import '../styles/pages/docs.css'

const route = useRoute()
const router = useRouter()

const doc = ref(null)
const following = ref(false)
const pendingFollow = ref(false)
const toc = ref([])
const commentAnchors = ref([])
// 作者页边批注（来自正文 ^^[…] 语法），渲染到右侧栏。
const annotations = ref([])
const proseRef = ref(null)
const related = ref([])
const prevArticle = ref(null)
const nextArticle = ref(null)
const loading = ref(true)
const notFound = ref(false)
const shareOpen = ref(false)
const { progress, activeId, refresh: refreshReading } = useReadingProgress()
const { level: temperatureLevel } = useReadingTemperature(progress)
const { rightCollapsed, toggleSide } = useReadingLayout()

const canEdit = computed(() => {
  if (!doc.value || !auth.user) return false
  return doc.value.author.id === auth.user.id || auth.user.role === 'admin'
})

const articleToc = computed(() => toc.value.filter((item) => item.level <= 3))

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

const recentViews = ref(0)
const presence = usePresence(() => route.params.id, recentViews)
const presenceText = computed(() => (doc.value ? presenceLabel(presence.count.value, recentViews.value) : ''))

async function load() {
  loading.value = true
  notFound.value = false
  related.value = []
  prevArticle.value = null
  nextArticle.value = null
  try {
    const data = await api.get(`/docs/${route.params.id}`)
    // 访问边界：/articles/:id 只服务 article。文档去 /docs/:id，问答/书单/报告
    // 没有单篇页，回到各自列表——此前非 article 会被文章样式渲染并写进浏览记录。
    if (data.doc.kind !== 'article') {
      router.replace(kindDetailPath(data.doc.kind, data.doc.id))
      return
    }
    doc.value = data.doc
    recordVisit({ path: `/articles/${data.doc.id}`, title: data.doc.title, kind: 'article' })
    recentViews.value = data.recentViews || 0
    setInteractions(data)
    following.value = data.followingAuthor
    loadRelated(data.doc.id)
    loadNeighbors(data.doc.id)
  } catch (err) {
    if (err.status === 404) notFound.value = true
    else toastError(err)
  } finally {
    loading.value = false
    nextTick(refreshReading)
  }
}

async function loadRelated(id) {
  try {
    const data = await api.get(`/docs/${id}/related`)
    related.value = data.items
  } catch {
    related.value = []
  }
}

async function loadNeighbors(id) {
  try {
    const data = await api.get(`/docs/${id}/neighbors`)
    prevArticle.value = data.prev || null
    nextArticle.value = data.next || null
  } catch {
    prevArticle.value = null
    nextArticle.value = null
  }
}

function requireLogin() {
  if (auth.user) return true
  router.push({ path: '/login', query: { redirect: route.fullPath } })
  return false
}

const { liked, favorited, pendingLike, pendingFav, setInteractions, toggleLike, toggleFavorite } =
  useDocInteractions(doc, { requireLogin })

async function toggleFollow() {
  if (!requireLogin() || pendingFollow.value) return
  await guardBusy(pendingFollow, async () => {
    try {
      const username = doc.value.author.username
      const data = following.value
        ? await api.del(`/users/${username}/follow`)
        : await api.post(`/users/${username}/follow`)
      following.value = data.following
      toast(data.following ? `已关注 ${doc.value.author.nickname}` : '已取消关注')
    } catch (err) {
      toastError(err)
    }
  })
}

const shareUrl = computed(() => (doc.value ? `${window.location.origin}/articles/${doc.value.id}` : ''))

function share() {
  shareOpen.value = true
}

onMounted(load)
watch(
  () => route.params.id,
  load
)
</script>

<template>
  <div class="page article-page">
    <ReadingBar v-if="doc && !loading" :progress="progress" :level="temperatureLevel" />
    <TocDrawer v-if="doc && articleToc.length" :items="articleToc" :active-id="activeId" />
    <ArticleSkeleton v-if="loading" />

    <div v-else-if="notFound" class="container page-loading">
      <EmptyState icon="info" title="这篇文章不存在" description="它可能被删除，或者还是一个没有公开的草稿。">
        <RouterLink to="/articles" class="btn btn-ghost btn-sm">返回文章列表</RouterLink>
      </EmptyState>
    </div>

    <article v-else-if="doc" class="container article-container">
      <div v-if="doc.status === 'draft'" class="draft-banner">
        <Icon name="info" :size="16" />
        这是草稿，只有你能看到。发布后才会计入文章列表。
      </div>

      <header class="article-head">
        <div class="article-kicker">
          <RouterLink to="/articles" class="kicker-link">文章</RouterLink>
          <template v-if="doc.category">
            <span class="kicker-sep" aria-hidden="true">/</span>
            <RouterLink
              :to="{ name: 'articles', query: { category: String(doc.category.id) } }"
              class="kicker-category"
            >
              {{ doc.category.name }}
            </RouterLink>
          </template>
          <span class="kicker-sep" aria-hidden="true">/</span>
          <span>{{ shortDate(doc.publishedAt || doc.createdAt) }}</span>
        </div>
        <h1>{{ doc.title }}</h1>
        <p v-if="doc.abstract" class="article-abstract">{{ doc.abstract }}</p>

        <div class="article-byline">
          <RouterLink :to="`/u/${doc.author.username}`" class="byline-author">
            <UserAvatar :username="doc.author.username" :nickname="doc.author.nickname" :size="40" />
            <span class="byline-text">
              <strong>{{ doc.author.nickname }}</strong>
              <span>{{ formatDate(doc.publishedAt || doc.createdAt) }}</span>
            </span>
          </RouterLink>
          <div class="byline-meta">
            <span><Icon name="eye" :size="15" /> {{ formatNumber(doc.viewCount) }}</span>
            <span v-if="presenceText" class="byline-presence">{{ presenceText }}</span>
            <span><Icon name="clock" :size="15" /> {{ readingTime(doc.content) }} 分钟</span>
            <RouterLink v-if="auth.user" :to="{ name: 'ask', query: { doc: doc.id } }" class="text-link"><Icon name="spark" :size="14" /> 问 AI</RouterLink>
            <RouterLink v-if="canEdit" :to="`/write/${doc.id}`" class="text-link"><Icon name="edit" :size="14" /> 编辑</RouterLink>
          </div>
        </div>
      </header>

      <figure class="article-cover">
        <CoverImage :doc="doc" />
      </figure>

      <div v-if="doc.series" class="article-series-note">
        <Icon name="layers" :size="15" />
        <span>收录于合集</span>
        <RouterLink :to="`/series/${doc.series.id}`">{{ doc.series.title }}</RouterLink>
        <span v-if="doc.seriesOrder">第 {{ doc.seriesOrder }} 篇</span>
      </div>

      <div class="article-layout" :class="{ 'right-collapsed': rightCollapsed, 'has-annotations': annotations.length }">
        <div class="article-body">
          <ReadingTools
            show-right
            :right-collapsed="rightCollapsed"
            @toggle="toggleSide($event.side)"
          />
          <TranslateToggle
            :source="doc.content"
            :comment-anchors="commentAnchors"
            @toc="toc = $event"
            @annotations="annotations = $event"
          />

          <div v-if="doc.tags?.length" class="article-tags">
            <Icon name="tag" :size="15" />
            <TagPill v-for="tag in doc.tags" :key="tag" :name="tag" />
          </div>

          <AttachmentList :attachments="doc.attachments || []" />

          <DocActions
            class="doc-actions--mobile"
            :doc="doc"
            :liked="liked"
            :favorited="favorited"
            :pending-like="pendingLike"
            :pending-fav="pendingFav"
            layout="inline"
            show-message
            @like="toggleLike"
            @favorite="toggleFavorite"
            @share="share"
          />

          <div class="author-card">
            <RouterLink :to="`/u/${doc.author.username}`">
              <UserAvatar :username="doc.author.username" :nickname="doc.author.nickname" :size="52" />
            </RouterLink>
            <div class="author-card-main">
              <div class="author-card-name">
                <RouterLink :to="`/u/${doc.author.username}`">{{ doc.author.nickname }}</RouterLink>
                <span>@{{ doc.author.username }}</span>
              </div>
              <p>{{ doc.author.bio || '这个人还没有写简介。' }}</p>
            </div>
            <div v-if="auth.user && auth.user.id !== doc.author.id" class="author-card-actions">
              <button
                class="btn btn-sm"
                :class="following ? 'btn-ghost' : 'btn-primary'"
                type="button"
                :disabled="pendingFollow"
                :aria-busy="pendingFollow || undefined"
                @click="toggleFollow"
              >
                <Icon :name="following ? 'following' : 'follow'" :size="15" />
                {{ following ? '已关注' : '关注' }}
              </button>
            </div>
            <div v-else-if="!auth.user" class="author-card-actions">
              <button class="btn btn-ghost btn-sm" type="button" @click="toggleFollow">关注作者</button>
            </div>
          </div>

          <nav v-if="prevArticle || nextArticle" class="docs-pager article-pager">
            <RouterLink v-if="prevArticle" :to="`/articles/${prevArticle.id}`" class="pager-link">
              <span class="pager-label"><Icon name="arrowLeft" :size="14" /> 上一篇</span>
              <strong>{{ prevArticle.title }}</strong>
            </RouterLink>
            <span v-else></span>
            <RouterLink v-if="nextArticle" :to="`/articles/${nextArticle.id}`" class="pager-link pager-link--right">
              <span class="pager-label">下一篇 <Icon name="arrowRight" :size="14" /></span>
              <strong>{{ nextArticle.title }}</strong>
            </RouterLink>
          </nav>

          <section v-if="related.length" class="related-section">
            <header class="section-head section-head--tight">
              <div>
                <span class="eyebrow">继续阅读</span>
                <h2>相关文章</h2>
              </div>
            </header>
            <div class="related-list">
              <RouterLink v-for="item in related" :key="item.id" :to="`/articles/${item.id}`" class="related-row">
                <span class="related-kind">文章</span>
                <span class="related-main">
                  <strong>{{ item.title }}</strong>
                  <span>{{ item.abstract }}</span>
                </span>
                <Icon name="arrowRight" :size="16" />
              </RouterLink>
            </div>
          </section>

          <DocTimeline :doc-id="doc.id" :can-edit="canEdit" />
          <Backlinks :doc-id="doc.id" />

          <ErrataNotice :doc-id="doc.id" />

          <!-- 正文很长时滚到底部就只剩评论区：这里补一条回列表的路，
               读者不用再滚回页首或点导航。 -->
          <div class="article-back-row">
            <RouterLink to="/articles" class="text-link article-back">
              <Icon name="arrowLeft" :size="14" /> 返回文章列表
            </RouterLink>
            <!-- 读完一篇的人最可能想「继续追更」：把订阅入口放到这个位置。 -->
            <a class="text-link article-subscribe" href="/feed.xml">
              <Icon name="cloud" :size="14" /> 订阅 RSS，追更不再丢
            </a>
          </div>

          <CommentSection :doc-id="doc.id" :open="doc.openComment !== false" @count="doc.commentCount = $event" @anchors="commentAnchors = $event" />
        </div>

        <ArticleAnnotations v-if="!rightCollapsed" :notes="annotations" />

        <aside class="article-aside">
          <DocActions
            :doc="doc"
            :liked="liked"
            :favorited="favorited"
            :pending-like="pendingLike"
            :pending-fav="pendingFav"
            layout="aside"
            show-message
            @like="toggleLike"
            @favorite="toggleFavorite"
            @share="share"
          />
          <div v-if="articleToc.length" class="aside-toc">
            <h4>目录</h4>
            <nav class="toc">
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
        </aside>
      </div>
      <ShareCard v-if="shareOpen" :doc="doc" :url="shareUrl" @close="shareOpen = false" />
      <LiveDocAsk v-if="doc.liveDoc" :doc-id="doc.id" :doc-title="doc.title" />
    </article>
  </div>
</template>
