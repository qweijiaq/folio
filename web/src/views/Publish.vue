<script setup>
import { computed, onMounted, provide, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api/client'
import { toast, toastError } from '../stores/toast'
import { invalidate as invalidateTaxonomy, loadCategories } from '../stores/taxonomy'
import { invalidateDocLinks } from '../composables/useDocLinks'
import { confirmDialog } from '../stores/confirm'
import {
  beginBatchRun,
  chapterDedupeKey,
  createBatchCursor,
  finishBatchRun,
  markChapterCreated,
  markChapterFailed,
  scopeDedupeKey,
} from '../utils/batch'
import MarkdownView from '../components/MarkdownView.vue'
import { usePageMeta } from '../composables/usePageMeta'
import ImportPanel from './publish/ImportPanel.vue'
import SettingsPanel from './publish/SettingsPanel.vue'
import ReviewPanel from './publish/ReviewPanel.vue'
import { applyEdits, parseTags, hasRelativeImage, sameTitle } from './publish/parse'
import { parentBlockedMessage, reviewTargets, unpublishedParent } from './publish/chapters'
import '../styles/pages/publish.css'

usePageMeta(() => ({ title: '发布助手', description: '导入 Markdown、上传图片、AI 审校并创建草稿', noindex: true }))

const router = useRouter()

// 拆分契约（provide/inject）：Publish 是一个强耦合工作流（导入结果、发布参数、
// 审校上下文互相引用），因此不像 Admin 那样每面板自加载，而是壳层建一个共享
// reactive 模型 provide('publishModel')，ImportPanel/SettingsPanel/ReviewPanel
// 注入后就地读写；请求参数、时机与拆分前逐字段一致。
// pendingImages/canPublish/tags 是挂在模型上的 computed（reactive 会自动解包）。
const model = reactive({
  rawMarkdown: '',
  fileName: '',
  zipImages: [],
  chapters: [],
  bookTitle: '',
  uploading: false,
  uploadedCount: 0,
  reusedCount: 0,
  imagesUploaded: true,
  title: '',
  abstract: '',
  tagsText: '',
  targetKind: 'doc',
  categoryID: null,
  parentID: null,
  allDocs: [],
  referenceID: null,
  referenceContent: '',
  referenceTitle: '',
  referenceLoading: false,
  autoTree: true,
  rootTitle: '读书笔记',
  sectionTitle: '',
  rootFocus: false,
  sectionFocus: false,
  status: 'draft',
  searchHidden: false,
  perspective: 'god',
  removeAIFlavor: true,
  batchPublish: false,
  issues: [],
  edits: [],
  suggestedTitle: '',
  suggestedAbstract: '',
  suggestedTags: [],
  revisedMarkdown: ''
})
model.tags = computed(() => parseTags(model.tagsText))
model.pendingImages = computed(() => {
  if (model.zipImages.length && !model.imagesUploaded) return true
  if (hasRelativeImage(model.rawMarkdown)) return true
  return model.chapters.some((chapter) => hasRelativeImage(chapter.content))
})
model.canPublish = computed(() => Boolean(model.title.trim() && model.rawMarkdown.trim()))
// 上级文档还是草稿时不允许发布子文档：读者点不进父节点，子文档等于发进虚空。
// 只对文档类型且会挂到已有节点上的情况生效（自动建树的新节点本身就是 published）。
model.blockedParent = computed(() => {
  if (model.targetKind !== 'doc') return null
  return unpublishedParent(model.allDocs, {
    autoTree: model.autoTree,
    parentID: model.parentID,
    rootTitle: model.rootTitle,
    sectionTitle: model.sectionTitle
  })
})
model.parentBlockedMessage = computed(() => parentBlockedMessage(model.blockedParent))
provide('publishModel', model)

const reviewing = ref(false)
const markdownFormatting = ref(false)
const markdownBackup = ref(null)
const publishing = ref(false)
// 批量发布续传游标：batchId 每轮确认发布时生成，失败后重试沿用同批 dedupe 键。
const batchCursor = reactive(createBatchCursor())

function newBatchId() {
  return typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function'
    ? crypto.randomUUID()
    : `b-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`
}

const batchRetryLabel = computed(() =>
  model.batchPublish && model.chapters.length > 1 && batchCursor.batchId && batchCursor.failedAt >= 0
    ? `从第 ${batchCursor.failedAt + 1} 章重试`
    : ''
)

// 章节结构（数量或标题）一变，旧批次即作废：防止新导入的章节撞上旧 dedupe 键把旧
// 文档覆盖掉；图片替换等仅改正文的操作不影响续传。
watch(() => model.chapters.map((item) => item.title).join('\u0000'), () => finishBatchRun(batchCursor))

async function loadReference(id) {
  model.referenceContent = ''
  model.referenceTitle = ''
  if (!id) return true
  model.referenceLoading = true
  try {
    const data = await api.get(`/docs/${id}`)
    const doc = data.doc || {}
    model.referenceContent = doc.content || ''
    model.referenceTitle = doc.title || ''
    localStorage.setItem('folio.publish.reference', String(id))
    return Boolean(model.referenceContent)
  } catch (err) {
    toastError(err)
    return false
  } finally {
    model.referenceLoading = false
  }
}

watch(
  () => model.referenceID,
  (id) => {
    if (!id) {
      model.referenceContent = ''
      model.referenceTitle = ''
      localStorage.removeItem('folio.publish.reference')
      return
    }
    loadReference(id)
  }
)

async function formatMarkdown() {
  const targets = model.chapters.length > 1
    ? model.chapters.map((chapter) => chapter.content)
    : [model.rawMarkdown]
  if (!targets.some((item) => item.trim())) {
    toast('先导入或粘贴正文')
    return
  }
  const ok = await confirmDialog({
    title: 'Markdown 排版',
    message: model.chapters.length > 1
      ? `AI 会依次整理 ${model.chapters.length} 个章节的标题层级、空行、列表和链接语法，不改写正文。`
      : 'AI 会整理标题层级、空行、列表、代码围栏和链接语法，不改写正文。应用后可以撤销。',
    confirmText: '开始排版'
  })
  if (!ok) return
  markdownFormatting.value = true
  try {
    const results = []
    for (const content of targets) {
      if (!content.trim()) {
        results.push(content)
        continue
      }
      const data = await api.post('/admin/markdown/format', { content })
      results.push(data.markdown || content)
    }
    const backup = {
      raw: model.rawMarkdown,
      chapters: model.chapters.map((chapter) => chapter.content)
    }
    if (model.chapters.length > 1) {
      model.chapters = model.chapters.map((chapter, index) => ({ ...chapter, content: results[index] }))
      model.rawMarkdown = results[0]
    } else {
      model.rawMarkdown = results[0]
    }
    markdownBackup.value = backup
    toast(model.chapters.length > 1 ? `已排版 ${results.length} 个章节` : 'Markdown 已排版，可撤销')
  } catch (err) {
    toastError(err)
  } finally {
    markdownFormatting.value = false
  }
}

function undoMarkdownFormat() {
  if (!markdownBackup.value) return
  model.rawMarkdown = markdownBackup.value.raw
  model.chapters = model.chapters.map((chapter, index) => ({
    ...chapter,
    content: markdownBackup.value.chapters[index] ?? chapter.content
  }))
  markdownBackup.value = null
  toast('已撤销排版')
}

async function review() {
  if (!model.rawMarkdown.trim()) {
    toast('先导入或粘贴正文')
    return
  }
  if (model.referenceID && !model.referenceContent) {
    const ok = await loadReference(model.referenceID)
    if (!ok) {
      toast('参考文档读取失败，请换一篇或取消参考')
      return
    }
  }
  reviewing.value = true
  // 逐章审校：批量导入时 rawMarkdown 只是第一章，其余章节此前从未被检查。
  // 问题/建议按「第 N 章」前缀汇总，标题/摘要/标签建议取第一份非空结果。
  const targets = reviewTargets(model.chapters, model.rawMarkdown)
  const issues = []
  const edits = []
  const usesChapters = targets.length > 1
  let suggestedTitle = ''
  let suggestedAbstract = ''
  let suggestedTags = []
  try {
    for (const target of targets) {
      if (!target.content.trim()) continue
      const label = usesChapters ? `${target.title}：` : ''
      const data = await api.post('/admin/publish/review', {
        content: target.content,
        title: usesChapters ? target.title : model.title,
        abstract: model.abstract,
        tags: model.tags,
        perspective: model.perspective,
        mode: model.removeAIFlavor ? 'full' : 'proofread',
        kind: model.targetKind,
        reference: model.referenceContent,
        referenceTitle: model.referenceTitle
      })
      for (const issue of data.issues || []) issues.push(`${label}${issue}`)
      for (const edit of data.edits || []) edits.push({ ...edit, chapter: usesChapters ? target.title : '' })
      if (!suggestedTitle && data.title) suggestedTitle = data.title
      if (!suggestedAbstract && data.abstract) suggestedAbstract = data.abstract
      if (!suggestedTags.length && Array.isArray(data.tags)) suggestedTags = data.tags
    }
    model.issues = issues
    model.edits = edits
    model.suggestedTitle = suggestedTitle
    model.suggestedAbstract = suggestedAbstract
    model.suggestedTags = suggestedTags
    model.revisedMarkdown = applyEdits(model.rawMarkdown, edits.filter((edit) => !edit.chapter))
    toast(
      usesChapters
        ? `已审校 ${targets.length} 个章节：${issues.length} 个问题，${edits.length} 条修改建议`
        : `审校完成：${issues.length} 个问题，${edits.length} 条修改建议`
    )
  } catch (err) {
    toastError(err)
  } finally {
    reviewing.value = false
  }
}

async function ensureDoc(docTitle, parent, dedupe) {
  const clean = docTitle.trim()
  if (!clean) return null
  const existing = model.allDocs.find(
    (item) => sameTitle(item.title, clean) && (parent ? item.parentID === parent : !item.parentID)
  )
  if (existing) return existing.id
  const data = await api.post('/docs', {
    kind: 'doc',
    title: clean,
    abstract: `${clean}目录。`,
    content: `# ${clean}\n\n这里收录相关文档。`,
    status: 'published',
    parentID: parent,
    searchHidden: true,
    ...(dedupe ? { dedupe } : null)
  })
  model.allDocs.push(data.doc)
  return data.doc.id
}

async function publish() {
  if (!model.canPublish) {
    toast('请填写标题和正文')
    return
  }
  if (model.blockedParent) {
    toast(model.parentBlockedMessage)
    return
  }
  if (model.uploading) {
    toast('图片还在上传，请稍候')
    return
  }
  if (model.pendingImages) {
    toast('还有图片是相对路径，请先上传图片后再发布')
    return
  }
  publishing.value = true
  try {
    const base = {
      title: model.title.trim(),
      abstract: model.abstract.trim(),
      content: model.rawMarkdown,
      tags: model.tags,
      status: model.status,
      openComment: true
    }

    if (model.batchPublish && model.chapters.length > 1) {
      // 先开批拿到 batchId：root/section 同带幂等键（batchId + '-root' / '-section'），
      // 防假失败重试重复建目录（服务端通用 dedupe 合并，内容有改动时覆盖）。
      const from = beginBatchRun(batchCursor, newBatchId)
      let rootId = null
      let sectionId = null
      try {
        rootId = model.autoTree
          ? await ensureDoc(model.rootTitle || '未命名目录', null, scopeDedupeKey(batchCursor, 'root'))
          : null
        sectionId = model.autoTree && model.sectionTitle.trim()
          ? await ensureDoc(model.sectionTitle, rootId, scopeDedupeKey(batchCursor, 'section'))
          : rootId
      } catch (err) {
        // 目录建失败也保批：记失败位置为第 1 章，下一轮沿用同 batchId，
        // root/section 撞上同键被服务端合并，不重复建目录。
        markChapterFailed(batchCursor, 0)
        toast(`目录创建失败（${err?.message || '请求未成功'}），点「从第 1 章重试」继续`)
        return
      }
      for (let index = from; index < model.chapters.length; index += 1) {
        const chapter = model.chapters[index]
        try {
          const data = await api.post('/docs', {
            ...base,
            kind: model.targetKind,
            title: chapter.title || '未命名章节',
            content: chapter.content,
            parentID: model.targetKind === 'doc' ? sectionId : null,
            categoryID: model.targetKind === 'article' ? model.categoryID : null,
            searchHidden: model.targetKind === 'doc' ? model.searchHidden : false,
            dedupe: chapterDedupeKey(batchCursor, index)
          })
          markChapterCreated(batchCursor, data)
        } catch (err) {
          markChapterFailed(batchCursor, index)
          toast(`第 ${index + 1} 章创建失败（${err?.message || '请求未成功'}），已建章节保留，点「从第 ${index + 1} 章重试」继续`)
          return
        }
      }
      toast(`已创建 ${batchCursor.created} 篇内容`)
      finishBatchRun(batchCursor)
      // 新建内容改变了链接与分类/标签集合：共享缓存失效，下次访问重取。
      invalidateDocLinks()
      invalidateTaxonomy()
      router.push(model.targetKind === 'doc' ? '/me?tab=docs' : '/me?tab=articles')
      return
    }

    let parent = model.parentID
    if (model.targetKind === 'doc' && model.autoTree) {
      const rootId = await ensureDoc(model.rootTitle || '未命名目录', null)
      parent = model.sectionTitle.trim()
        ? await ensureDoc(model.sectionTitle, rootId)
        : rootId
    }
    const data = await api.post('/docs', {
      ...base,
      kind: model.targetKind,
      parentID: model.targetKind === 'doc' ? parent : null,
      categoryID: model.targetKind === 'article' ? model.categoryID : null,
      searchHidden: model.targetKind === 'doc' ? model.searchHidden : false,
      seriesID: null,
      seriesOrder: 0,
      pinned: false,
      sort: 0
    })
    toast(model.status === 'published' ? '已发布' : '草稿已创建')
    invalidateDocLinks()
    invalidateTaxonomy()
    const section = model.targetKind === 'doc' ? 'docs' : 'articles'
    router.push(model.status === 'published' ? `/${section}/${data.doc.id}` : `/write/${data.doc.id}`)
  } catch (err) {
    toastError(err)
  } finally {
    publishing.value = false
  }
}

onMounted(async () => {
  try {
    const [treeData, mine] = await Promise.all([
      api.get('/doc-tree'),
      api.get('/me/docs', { kind: 'doc', pageSize: 50 }),
      loadCategories()
    ])
    const map = new Map()
    ;[...(treeData.items || []), ...(mine.items || [])].forEach((item) => map.set(item.id, item))
    model.allDocs = [...map.values()]
    const savedReference = Number(localStorage.getItem('folio.publish.reference') || 0)
    if (savedReference && model.allDocs.some((item) => item.id === savedReference)) {
      model.referenceID = savedReference
    }
  } catch (err) {
    toastError(err)
  }
})
</script>

<template>
  <div class="page publish-page">
    <div class="container">
      <header class="publish-head">
        <div>
          <span class="eyebrow">创作</span>
          <h1>发布助手</h1>
          <p class="page-lede">粘贴 Markdown 或上传 zip，自动上传图片、AI 审校、生成上级文档。</p>
        </div>
        <div class="publish-actions">
          <button class="btn btn-ghost btn-sm" type="button" :disabled="markdownFormatting" @click="formatMarkdown">
            {{ markdownFormatting ? '排版中…' : 'Markdown 排版' }}
          </button>
          <button v-if="markdownBackup" class="btn btn-ghost btn-sm" type="button" @click="undoMarkdownFormat">撤销排版</button>
          <button class="btn btn-ghost btn-sm" type="button" :disabled="reviewing" @click="review">
            {{ reviewing ? '审校中…' : 'AI 审校' }}
          </button>
          <button class="btn btn-primary btn-sm" type="button" :disabled="publishing || !model.canPublish || Boolean(model.blockedParent)" @click="publish">
            {{ publishing ? '创建中…' : batchRetryLabel || '创建草稿 / 发布' }}
          </button>
        </div>
      </header>
      <p v-if="model.blockedParent" class="hint publish-warn">{{ model.parentBlockedMessage }}</p>

      <div class="publish-grid">
        <ImportPanel />
        <SettingsPanel />
      </div>

      <ReviewPanel />

      <section class="publish-panel">
        <h2>4. 预览</h2>
        <MarkdownView :source="model.rawMarkdown" />
      </section>
    </div>
  </div>
</template>
