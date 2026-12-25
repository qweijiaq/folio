<script setup>
import { pageData, rememberDoc } from '../router/pageData'
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import { confirmDialog } from '../stores/confirm'
import { auth } from '../stores/auth'
import { toast, toastError } from '../stores/toast'
import { buildTree, flattenTree } from '../utils/tree'
import TextField from '../components/TextField.vue'
import HighlightText from '../components/HighlightText.vue'
import DocTree from '../components/DocTree.vue'
import ReaderHeader from '../components/ReaderHeader.vue'
import MarkdownView from '../components/MarkdownView.vue'
import CommentSection from '../components/CommentSection.vue'
import Backlinks from '../components/Backlinks.vue'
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
import '../styles/pages/docs.css'
import '../styles/pages/site-misc.css'

const route = useRoute()
const router = useRouter()

const doc = ref(null)
const treeItems = ref([])
const tree = ref([])
const flat = ref([])
const toc = ref([])
const loading = ref(true)
const notFound = ref(false)
const privateBlocked = ref(false)
const accessInfo = ref(null)
const cancellingAccess = ref(false)
const staff = computed(() => ['super_admin', 'admin'].includes(auth.user?.role))
const sideOpen = ref(false)
const sideToggle = ref(null)
const treePanel = ref(null)
const findButton = ref(null)
const findField = ref(null)
const finding = ref(false)
const filter = ref('')
const term = computed(() => filter.value.trim().toLowerCase())
const matches = computed(() => {
  if (!term.value) return []
  const parents = new Map(flat.value.map(node => [node.id, node]))
  return flat.value.filter(node => node.title.toLowerCase().includes(term.value))
    .map(node => ({ ...node, parentTitle: parents.get(node.parentID)?.title }))
})
function toggleFind() {
  finding.value = !finding.value
  filter.value = ''
  nextTick(() => {
    if (finding.value) findField.value?.focus()
    else {
      findButton.value?.focus({ preventScroll: true })
      revealCurrent()
    }
  })
}
function focusFirstMatch(event) {
  if (event.isComposing) return
  const link = treePanel.value?.querySelector(term.value ? '.tree-match' : '.tree-link')
  if (link) {
    event.preventDefault()
    link.focus()
  }
}
function escapeTree(event) {
  if (event.isComposing) return
  if (filter.value) {
    filter.value = ''
    findField.value?.focus()
  } else if (finding.value) toggleFind()
  else closeTree()
}
watch(term, value => {
  if (value && treePanel.value) treePanel.value.scrollTop = 0
  else nextTick(revealCurrent)
})

function closeTree() {
  filter.value = ''
  finding.value = false
  if (!sideOpen.value) {
    nextTick(revealCurrent)
    return
  }
  sideOpen.value = false
  sideToggle.value?.focus({ preventScroll: true })
}

function revealCurrent() {
  const panel = treePanel.value
  const row = panel?.querySelector('.doc-tree-row.active')
  if (!row || !panel.clientHeight) return
  const bounds = panel.getBoundingClientRect()
  const { top, bottom } = row.getBoundingClientRect()
  if (top < bounds.top || bottom > bounds.bottom) {
    panel.scrollTop += top - bounds.top - (panel.clientHeight - row.offsetHeight) / 2
  }
}

watch(sideOpen, open => {
  if (open) nextTick(revealCurrent)
  else filter.value = ''
})
const { progress, activeId, refresh: refreshReading } = useReadingProgress(toc)
const { level: temperatureLevel, dwellSeconds } = useReadingTemperature(progress)

const breadcrumbs = computed(() => {
  if (!doc.value) return []
  const byId = new Map(treeItems.value.map((item) => [item.id, item]))
  const chain = []
  let current = { id: doc.value.id, title: doc.value.title, parentID: doc.value.parentID }
  for (let i = 0; i < 20 && current; i += 1) {
    chain.unshift({ id: current.id, title: current.title })
    const node = byId.get(current.id)
    const parentID = node ? node.parentID : current.parentID
    if (!parentID) break
    const parent = byId.get(parentID)
    if (!parent) break
    current = parent
  }
  return chain
})

const currentIndex = computed(() => flat.value.findIndex((item) => String(item.id) === String(doc.value?.id)))
const prevDoc = computed(() => (currentIndex.value > 0 ? flat.value[currentIndex.value - 1] : null))
const nextDoc = computed(() =>
  currentIndex.value >= 0 && currentIndex.value < flat.value.length - 1 ? flat.value[currentIndex.value + 1] : null
)

const visibleToc = computed(() => toc.value.filter((item) => item.level <= 3))

const docPrivate = computed(() => {
  if (!doc.value) return false
  const byId = new Map(treeItems.value.map((item) => [item.id, item]))
  let current = { id: doc.value.id, parentID: doc.value.parentID, private: Boolean(doc.value.private) }
  for (let i = 0; i < 20 && current; i += 1) {
    if (current.private) return true
    if (!current.parentID) break
    current = byId.get(current.parentID)
  }
  return false
})

usePageMeta(() => {
  const current = doc.value
  // 找不到的文档不写 canonical：自指 canonical 会把死链固化成规范地址。
  if (!current) return { title: notFound.value ? '文档不存在' : '文档', description: '知微知识库', image: '/api/art/cover.png?seed=docs&kind=site', noindex: true }
  const image = `/api/art/cover.png?seed=doc-${current.id}&kind=doc`
  return {
    title: current.title,
    description: current.abstract || '',
    image,
    type: 'article',
    url: `/docs/${current.id}`,
    published: current.publishedAt || current.createdAt,
    modified: current.updatedAt,
    tags: current.tags || [],
    jsonLd: {
      '@context': 'https://schema.org',
      '@type': 'TechArticle',
      headline: current.title,
      description: current.abstract || '',
      datePublished: current.publishedAt || current.createdAt,
      dateModified: current.updatedAt,
      image: new URL(image, window.location.origin).href,
      mainEntityOfPage: `${window.location.origin}/docs/${current.id}`,
      author: {
        '@type': 'Person',
        name: current.author?.nickname,
        url: `${window.location.origin}/u/${current.author?.username}`
      },
      ...(current.tags?.length ? { keywords: current.tags.join(',') } : {})
    }
  }
})

// load 加载文档详情、目录与系列进度。
let loadVersion = 0
async function load() {
  loading.value = !doc.value
  const id = route.params.id
  const version = ++loadVersion
  notFound.value = false
  privateBlocked.value = false
  accessInfo.value = null
  try {
    const [docData, treeData] = await pageData(route)
    if (version !== loadVersion || route.params.id !== id) return
    if (docData.doc.kind !== 'doc') {
      // /docs/:id 只服务 doc：文章回 /articles/:id，资源型回各自列表页。
      router.replace(kindDetailPath(docData.doc.kind, docData.doc.id))
      return
    }
    dwellSeconds.value = 0
    toc.value = []
    doc.value = docData.doc
    setInteractions(docData)
    treeItems.value = treeData.items
    tree.value = buildTree(treeData.items)
    flat.value = flattenTree(tree.value)
    if (currentIndex.value >= 0) rememberDoc(doc.value.id)
    nextTick(revealCurrent)
  } catch (err) {
    if (version !== loadVersion || route.params.id !== id) return
    doc.value = null
    if (err.status === 403) {
      privateBlocked.value = true
      await loadAccessInfo()
    } else if (err.status === 404) {
      notFound.value = true
    } else {
      toastError(err)
    }
  } finally {
    if (version === loadVersion) {
      loading.value = false
      nextTick(refreshReading)
    }
  }
}

// loadAccessInfo 加载当前用户对该文档的访问权限。
async function loadAccessInfo() {
  const version = loadVersion
  try {
    const data = await api.get(`/docs/${route.params.id}/access`)
    if (version === loadVersion) accessInfo.value = data
  } catch (err) {
    if (version !== loadVersion) return
    accessInfo.value = { private: true, canView: false, status: 'none' }
    toastError(err)
  }
}

// cancelAccess 取消已提交的访问申请。
async function cancelAccess() {
  const requestID = accessInfo.value?.requestID
  if (!requestID || cancellingAccess.value) return
  if (!(await confirmDialog({ title: '撤回阅读申请', message: '撤回这条阅读申请？', confirmText: '撤回' }))) return
  cancellingAccess.value = true
  try {
    await api.del(`/access-requests/${requestID}`)
    accessInfo.value = { ...(accessInfo.value || {}), status: 'none', requestID: 0 }
    toast('已撤回阅读申请')
  } catch (err) {
    toastError(err)
  } finally {
    cancellingAccess.value = false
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

// goDoc 跳转到指定文档或系列。
function goDoc(id) {
  sideOpen.value = false
  router.push(`/docs/${id}`)
}

onMounted(load)
watch(
  () => route.params.id,
  () => {
    if (route.name !== 'doc') return
    closeTree()
    load()
  }
)
</script>

<template>
  <div class="page docs-page">
    <ReadingBar v-if="doc && !loading" :progress="progress" :level="temperatureLevel" />
    <TocDrawer v-if="doc && visibleToc.length" keep-on-desktop :items="visibleToc" :active-id="activeId" title="本页目录" />
    <ArticleSkeleton v-if="loading" />

    <div v-else-if="notFound" class="container page-loading">
      <EmptyState icon="info" title="这篇文档不存在" description="它可能被删除，或者还没有公开。">
        <RouterLink to="/docs" class="btn btn-ghost btn-sm">返回知识库</RouterLink>
      </EmptyState>
    </div>

    <div v-else-if="privateBlocked" class="container page-loading private-access-page">
      <section class="private-access-card">
        <span class="private-access-icon"><Icon name="lock" :size="24" /></span>
        <h1>这篇文档仅作者可见</h1>
        <p class="private-access-owner" v-if="accessInfo?.owner">
          作者：<RouterLink :to="`/u/${accessInfo.owner.username}`">{{ accessInfo.owner.nickname }}</RouterLink>
        </p>
        <p class="private-access-lede">此文档仅限已获授权的读者访问。</p>

        <p v-if="!accessInfo" class="muted loading-line">正在检查阅读权限…</p>
        <template v-else-if="!auth.user">
          <RouterLink :to="{ path: '/login', query: { redirect: route.fullPath } }" class="btn btn-primary btn-sm">登录后查看权限</RouterLink>
        </template>
        <template v-else-if="accessInfo.status === 'pending'">
          <div class="private-access-status">
            <strong>申请已提交</strong>
            <span>请等待作者处理，处理结果会出现在「消息 → 通知」里。</span>
          </div>
          <button v-if="accessInfo.requestID" class="btn btn-ghost btn-sm" type="button" :disabled="cancellingAccess" @click="cancelAccess">
            {{ cancellingAccess ? '撤回中…' : '撤回申请' }}
          </button>
        </template>
        <template v-else-if="accessInfo.status === 'approved'">
          <div class="private-access-status is-approved">
            <strong>已通过申请</strong>
            <span>刷新页面即可开始阅读。</span>
          </div>
          <button class="btn btn-primary btn-sm" type="button" @click="load">刷新阅读</button>
        </template>

        <RouterLink to="/docs" class="text-link private-access-back">返回知识库</RouterLink>
      </section>
    </div>

    <div v-else-if="!doc" class="container page-loading">
      <button type="button" class="btn btn-ghost" @click="load">重新加载文档</button>
    </div>
    <template v-else>
      <div class="container docs-topbar">
        <button ref="sideToggle" class="docs-side-toggle" type="button" aria-controls="docs-sidebar" :aria-expanded="sideOpen" @click="sideOpen = !sideOpen" @keydown.esc="closeTree">
          <Icon :name="sideOpen ? 'close' : 'layers'" :size="16" />
          {{ sideOpen ? '收起目录' : '文档目录' }}
        </button>
        <RouterLink v-if="staff" to="/write?kind=doc" class="text-link docs-create"><Icon name="plus" :size="15" />新建文档</RouterLink>
      </div>

      <div class="container docs-layout docs-layout--toc">
        <aside id="docs-sidebar" class="docs-side" :class="{ open: sideOpen }" aria-label="文档目录" @keydown.esc="escapeTree">
          <div class="docs-side-head">
            <span>文档目录</span>
            <button ref="findButton" type="button" class="icon-btn tree-find" aria-controls="tree-query"
              :aria-expanded="finding" :aria-label="finding ? '关闭目录查找' : '在目录中查找'" @click="toggleFind">
              <Icon :name="finding ? 'close' : 'search'" :size="15" />
            </button>
            <RouterLink v-if="staff" to="/write?kind=doc" class="text-link docs-create"><Icon name="plus" :size="15" />新建文档</RouterLink>
          </div>
          <div v-show="finding || sideOpen" id="tree-query" class="tree-query">
            <TextField ref="findField" v-model="filter" type="text" clearable aria-label="查找文档标题"
              placeholder="查找文档标题" @keydown.down="focusFirstMatch" />
          </div>
          <nav ref="treePanel" class="docs-tree-panel" aria-label="文档列表">
            <div v-if="term" class="tree-results">
              <p v-if="!matches.length" role="status" class="hint">没有匹配的文档</p>
              <RouterLink v-for="node in matches" :key="node.id" class="tree-match" :to="'/docs/' + node.id"
                @click="node.id === doc.id && closeTree()">
                <HighlightText :text="node.title" :query="term" />
                <small v-if="node.parentTitle">{{ node.parentTitle }}</small>
              </RouterLink>
            </div>
            <DocTree v-show="!term" :nodes="tree" :active-id="doc.id" :active-path="breadcrumbs.map(crumb => crumb.id)" @reselect="closeTree" />
            <p v-if="!term && !tree.length" class="muted docs-side-empty">暂无其他文档。</p>
          </nav>
          <div id="reading-side"></div>
        </aside>

        <article :key="doc.id" class="docs-article">
          <div v-if="doc.status === 'draft'" class="draft-banner">
            <Icon name="info" :size="16" />
            这是草稿，只有你能看到。
          </div>

          <ReaderHeader :doc="doc" :is-private="docPrivate">
            <nav v-if="breadcrumbs.length > 1" class="breadcrumb" aria-label="面包屑">
              <RouterLink to="/docs">知识库</RouterLink>
              <template v-for="crumb in breadcrumbs.slice(0, -1)" :key="crumb.id">
                <span class="crumb-sep" aria-hidden="true">/</span>
                <RouterLink :to="`/docs/${crumb.id}`">{{ crumb.title }}</RouterLink>
              </template>
            </nav>
          </ReaderHeader>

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

            <MarkdownView :source="doc.content" @toc="toc = $event" />

            <div v-if="doc.tags?.length" class="article-tags">
              <Icon name="tag" :size="15" />
              <TagOverflow :key="doc.id" v-slot="{ item }" :tags="doc.tags" expandable>
                <TagPill :name="item.label" :title="item.label" />
              </TagOverflow>
            </div>

            <AttachmentList :attachments="doc.attachments || []" />
          </div>

          <nav v-if="prevDoc || nextDoc" class="docs-pager" aria-label="文档翻页">
            <button v-if="prevDoc" type="button" class="pager-link" @click="goDoc(prevDoc.id)">
              <span class="pager-label"><Icon name="arrowLeft" :size="14" /> 上一篇</span>
              <strong>{{ prevDoc.title }}</strong>
            </button>
            <button v-if="nextDoc" type="button" class="pager-link pager-link--right" @click="goDoc(nextDoc.id)">
              <span class="pager-label">下一篇 <Icon name="arrowRight" :size="14" /></span>
              <strong>{{ nextDoc.title }}</strong>
            </button>
          </nav>

          <Backlinks :doc-id="doc.id" />

          <CommentSection :doc-id="doc.id" :open="doc.openComment !== false" @count="doc.commentCount = $event" />
        </article>

      </div>
    </template>
  </div>
</template>
