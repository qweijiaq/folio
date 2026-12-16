<script setup>
import { computed, provide, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api/client'
import { toast, toastError } from '../stores/toast'
import { invalidate as invalidateTaxonomy } from '../stores/taxonomy'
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
import ImportPanel from './publish/ImportPanel.vue'
import SettingsPanel from './publish/SettingsPanel.vue'
import { contentError, contentFields, flushTagInput } from './write/shared'
import { guessTitle, hasRelativeImage, sameTitle } from './publish/parse'
import { parentBlockedMessage, unpublishedParent } from './publish/chapters'
import '../styles/pages/publish.css'

const router = useRouter()

const props = defineProps({ kind: String, docs: Array, parentID: Number })
const emit = defineEmits(['close', 'insert'])
const model = reactive({
  reading: false,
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
  tags: [],
  tagsUi: { input: '' },
  kind: props.kind,
  categoryID: null,
  parentID: props.parentID,
  allDocs: [...props.docs],
  autoTree: false,
  rootTitle: '读书笔记',
  sectionTitle: '',
  rootFocus: false,
  sectionFocus: false,
  status: 'draft',
  searchHidden: false,
  batchPublish: false,
})
model.pendingImages = computed(() => {
  if (model.zipImages.length && !model.imagesUploaded) return true
  if (hasRelativeImage(model.rawMarkdown)) return true
  return model.chapters.some((chapter) => hasRelativeImage(chapter.content))
})
model.canPublish = computed(() => Boolean(model.title.trim() && model.rawMarkdown.trim()))
// 上级文档还是草稿时不允许发布子文档：读者点不进父节点，子文档等于发进虚空。
// 只对文档类型且会挂到已有节点上的情况生效（自动建树的新节点本身就是 published）。
model.blockedParent = computed(() => {
  if (model.kind !== 'doc') return null
  return unpublishedParent(model.allDocs, {
    autoTree: model.autoTree,
    parentID: model.parentID,
    rootTitle: model.rootTitle,
    sectionTitle: model.sectionTitle
  })
})
model.parentBlockedMessage = computed(() => parentBlockedMessage(model.blockedParent))
provide('publishModel', model)

const publishing = ref(false)
const batch = computed(() => model.batchPublish && model.chapters.length > 1)
const busy = computed(() => publishing.value || model.uploading || model.reading)
defineExpose({ busy })
// 批量发布续传游标：batchId 每轮确认发布时生成，失败后重试沿用同批 dedupe 键。
const batchCursor = reactive(createBatchCursor())

// newBatchId 生成发布批次的唯一标识。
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

// ensureDoc 确保待发布内容已保存为文档。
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

// publish 提交最终发布。
async function publish() {
  if (busy.value) return
  if (!model.title.trim() && model.rawMarkdown.trim()) model.title = guessTitle(model.rawMarkdown, '未命名')
  if (!model.canPublish) {
    toast('请填写标题和正文')
    return
  }
  if (batch.value && model.blockedParent) {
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
  flushTagInput(model, model.tagsUi)
  if (!batch.value) {
    emit('insert', { title: model.title.trim(), content: model.rawMarkdown, tags: model.tags, abstract: model.abstract })
    return
  }
  // 在创建目录和提交首篇前检查整批，避免中途才发现标题超限或正文为空。
  for (const [index, chapter] of model.chapters.entries()) {
    const problem = contentError(chapter, model.status)
    if (problem) {
      toast('第 ' + (index + 1) + ' 篇，' + problem)
      return
    }
  }
  const action = model.status === 'published' ? '发布' : '存为草稿'
  if (!await confirmDialog({
    title: '批量导入',
    message: '共 ' + model.chapters.length + ' 篇，将' + (model.status === 'published' ? '立即发布。' : '存为草稿。') +
      (model.kind === 'doc' && model.autoTree ? '新建的上级目录会立即公开。' : ''),
    confirmText: batchRetryLabel.value || action
  })) return
  publishing.value = true
  try {

    if (model.batchPublish && model.chapters.length > 1) {
      // 先开批拿到 batchId：root/section 同带幂等键（batchId + '-root' / '-section'），
      // 防假失败重试重复建目录（服务端通用 dedupe 合并，内容有改动时覆盖）。
      const from = beginBatchRun(batchCursor, newBatchId)
      let rootId = null
      let sectionId = null
      try {
        rootId = model.kind === 'doc' && model.autoTree
          ? await ensureDoc(model.rootTitle || '未命名目录', null, scopeDedupeKey(batchCursor, 'root'))
          : null
        sectionId = model.kind === 'doc' && model.autoTree && model.sectionTitle.trim()
          ? await ensureDoc(model.sectionTitle, rootId, scopeDedupeKey(batchCursor, 'section'))
          : model.autoTree ? rootId : model.parentID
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
            ...contentFields(model, model.status, sectionId),
            openComment: true,
            title: chapter.title.trim(),
            content: chapter.content,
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
      router.push({ name: 'admin', query: { tab: 'content', mine: '1', kind: model.kind } })
      return
    }

  } catch (err) {
    toastError(err)
  } finally {
    publishing.value = false
  }
}

</script>

<template>
  <section class="publish-page" aria-label="导入内容" :aria-busy="busy">
    <div :class="{ 'publish-grid': batch }" :inert="publishing">
      <ImportPanel />
      <SettingsPanel v-if="batch" />
    </div>
    <p v-if="batch && model.blockedParent" class="hint publish-warn">{{ model.parentBlockedMessage }}</p>
    <div class="form-actions">
      <button type="button" class="btn btn-ghost" :disabled="busy" @click="emit('close')">返回编辑器</button>
      <button type="button" class="btn btn-primary" :disabled="busy || !model.rawMarkdown.trim() || model.pendingImages || (batch && Boolean(model.blockedParent))" @click="publish">
        {{ busy ? '处理中…' : batch ? batchRetryLabel || '确认批量导入' : '导入编辑器' }}
      </button>
    </div>
  </section>
</template>
