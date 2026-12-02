<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import { confirmDialog } from '../stores/confirm'
import { auth } from '../stores/auth'
import { toast, toastError } from '../stores/toast'
import { categories, invalidate as invalidateTaxonomy, loadCategories } from '../stores/taxonomy'
import { invalidateDocLinks } from '../composables/useDocLinks'
import { buildTree, flattenTree } from '../utils/tree'
import CoverImage from '../components/CoverImage.vue'
import MarkdownView from '../components/MarkdownView.vue'
import Icon from '../components/Icon.vue'
import RevisionHistory from '../components/RevisionHistory.vue'
import { formatBytes } from '../utils/format'
import SelectBox from '../components/SelectBox.vue'
import { usePageMeta } from '../composables/usePageMeta'
import { useGuardedAsync } from '../composables/useRequest'

const route = useRoute()
const router = useRouter()

usePageMeta(() => ({ title: '写作', description: '知微编辑器', noindex: true }))

const form = reactive({
  kind: route.query.kind === 'doc' ? 'doc' : 'article',
  title: '',
  abstract: '',
  content: '',
  tags: [],
  attachments: [],
  status: 'draft',
  publishAt: '',
  parentID: route.query.parent ? Number(route.query.parent) : null,
  categoryID: null,
  seriesID: null,
  seriesOrder: 0,
  private: false,
  searchHidden: false,
  pinned: false,
  openComment: true,
  sort: 0
})

const tagInput = ref('')
const textarea = ref(null)
const fileInput = ref(null)
const doc = ref(null)
const parentItems = ref([])
const seriesOptions = ref([])
const loading = ref(true)
const saving = ref('')
const preview = ref(true)
const uploading = ref(false)
const aiEnabled = ref(false)
const aiLoading = ref(false)
const attachmentInput = ref(null)
const attachmentUploading = ref(false)
const attachmentLinkOpen = ref(false)
const attachmentLink = reactive({ title: '', url: '' })
const markdownFormatting = ref(false)
const markdownBackup = ref('')
const savedSnapshot = ref('')
const draftAvailable = ref(null)
const revisionOpen = ref(false)
const draftSavedAt = ref(0)
const fieldsCollapsed = ref(readStoredFlag('folio.editor.fieldsCollapsed'))
const categoryCreating = ref(false)
const categoryName = ref('')
const creatingCategory = ref(false)
const seriesCreating = ref(false)
const seriesTitle = ref('')
const creatingSeries = ref(false)
let autoSaveTimer = null

function readStoredFlag(key) {
  try {
    return localStorage.getItem(key) === '1'
  } catch {
    return false
  }
}

function toggleFields() {
  fieldsCollapsed.value = !fieldsCollapsed.value
  try {
    localStorage.setItem('folio.editor.fieldsCollapsed', fieldsCollapsed.value ? '1' : '0')
  } catch {
    /* 隐私模式可能不可用 */
  }
}

async function createCategoryInline() {
  const name = categoryName.value.trim()
  if (!name || creatingCategory.value) return
  creatingCategory.value = true
  try {
    const data = await api.post('/categories', { name, sort: 0 })
    categories.value.push({ ...data.category, count: 0 })
    form.categoryID = data.category.id
    categoryName.value = ''
    categoryCreating.value = false
    // 计数/列表以服务端为准：失效共享缓存，下次进入列表页重取。
    invalidateTaxonomy()
    toast('分类已创建并选中')
  } catch (err) {
    toastError(err)
  } finally {
    creatingCategory.value = false
  }
}

async function createSeriesInline() {
  const title = seriesTitle.value.trim()
  if (!title || creatingSeries.value) return
  creatingSeries.value = true
  try {
    const data = await api.post('/series', { title, description: '' })
    seriesOptions.value.unshift({ ...data.series, count: 0 })
    form.seriesID = data.series.id
    seriesTitle.value = ''
    seriesCreating.value = false
    toast('合集已创建并选中')
  } catch (err) {
    toastError(err)
  } finally {
    creatingSeries.value = false
  }
}

function toLocalInput(value) {
  if (!value) return ''
  const date = value instanceof Date ? value : new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  const pad = (n) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}

function scheduleText(value) {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  return date.toLocaleString('zh-CN', { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit' })
}

const editingId = computed(() => (route.params.id ? Number(route.params.id) : 0))
const isEdit = computed(() => Boolean(editingId.value))
const wordCount = computed(() => (form.content || '').replace(/\s/g, '').length)
const coverSeed = computed(() => editingId.value || `new-${form.kind}`)
const coverCategory = computed(() => categories.value.find((item) => String(item.id) === String(form.categoryID))?.name || '')
const categoryOptions = computed(() => [
  { value: null, label: '未分类' },
  ...categories.value.map((category) => ({ value: category.id, label: category.name }))
])
const seriesSelectOptions = computed(() => [
  { value: null, label: '不属于合集' },
  ...seriesOptions.value.map((series) => ({ value: series.id, label: `${series.title}（${series.count}）` }))
])
const parentSelectOptions = computed(() => [
  { value: null, label: '无（顶级文档）' },
  ...parentOptions.value.map((item) => ({
    value: item.id,
    label: `${'　'.repeat(item.depth)}${item.title}${item.private ? '（私密）' : ''}`
  }))
])
const minPublishAt = computed(() => toLocalInput(new Date(Date.now() + 60 * 1000)))
const publishAction = computed(() => (form.publishAt && form.status !== 'published' ? 'scheduled' : 'published'))
const statusLabel = computed(() => {
  if (dirty.value) return '未保存'
  if (form.status === 'published') return '已发布'
  if (form.status === 'scheduled') return '定时发布'
  return '草稿'
})
const publishLabel = computed(() => {
  if (saving.value === 'scheduled') return '定时中…'
  if (saving.value === 'published') return '发布中…'
  if (form.publishAt && form.status !== 'published') return form.status === 'scheduled' ? '更新定时' : '定时发布'
  return form.status === 'published' ? '更新并发布' : '发布'
})
const parentPrivate = computed(() => {
  if (form.kind !== 'doc' || !form.parentID) return false
  const byId = new Map(parentItems.value.map((item) => [Number(item.id), item]))
  let current = byId.get(Number(form.parentID))
  for (let i = 0; i < 20 && current; i += 1) {
    if (current.private) return true
    current = current.parentID ? byId.get(Number(current.parentID)) : null
  }
  return false
})

function snapshot() {
  return JSON.stringify({
    kind: form.kind,
    title: form.title,
    abstract: form.abstract,
    content: form.content,
    tags: form.tags,
    attachments: form.attachments,
    status: form.status,
    publishAt: form.publishAt,
    parentID: form.parentID,
    categoryID: form.categoryID,
    seriesID: form.seriesID,
    seriesOrder: form.seriesOrder,
    private: form.private,
    searchHidden: form.searchHidden,
    pinned: form.pinned,
    openComment: form.openComment,
    sort: form.sort
  })
}

const dirty = computed(() => !loading.value && snapshot() !== savedSnapshot.value)
const draftTime = computed(() => {
  if (!draftAvailable.value?.savedAt) return ''
  return new Date(draftAvailable.value.savedAt).toLocaleString('zh-CN', {
    month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit'
  })
})
const autoSavedTime = computed(() => {
  if (!draftSavedAt.value) return ''
  return new Date(draftSavedAt.value).toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' })
})

function draftKey() {
  const owner = auth.user?.id || 0
  return editingId.value ? `folio.draft:${owner}:${editingId.value}` : `folio.draft:${owner}:new:${form.kind}`
}

function draftFields(source) {
  return {
    kind: source.kind,
    title: source.title || '',
    abstract: source.abstract || '',
    content: source.content || '',
    tags: Array.isArray(source.tags) ? source.tags : [],
    attachments: Array.isArray(source.attachments) ? source.attachments : [],
    status: source.status || 'draft',
    publishAt: source.publishAt ? toLocalInput(source.publishAt) : '',
    parentID: source.parentID ?? null,
    categoryID: source.categoryID ?? null,
    seriesID: source.seriesID ?? null,
    seriesOrder: Number(source.seriesOrder) || 0,
    private: Boolean(source.private),
    searchHidden: Boolean(source.searchHidden),
    pinned: Boolean(source.pinned),
    openComment: source.openComment !== false,
    sort: Number(source.sort) || 0
  }
}

function loadLocalDraft() {
  try {
    const raw = localStorage.getItem(draftKey())
    if (!raw) return
    const data = JSON.parse(raw)
    if (!data || !data.savedAt) {
      localStorage.removeItem(draftKey())
      return
    }
    if (isEdit.value && doc.value) {
      const serverTime = new Date(doc.value.updatedAt).getTime()
      if (Number(data.savedAt) < serverTime) {
        localStorage.removeItem(draftKey())
        return
      }
    }
    if (JSON.stringify(draftFields(data)) === snapshot()) {
      localStorage.removeItem(draftKey())
      return
    }
    draftAvailable.value = { ...draftFields(data), savedAt: data.savedAt }
  } catch {
    localStorage.removeItem(draftKey())
  }
}

function restoreLocalDraft() {
  if (!draftAvailable.value) return
  Object.assign(form, draftFields(draftAvailable.value))
  draftAvailable.value = null
  toast('已恢复本地草稿，记得保存')
}

function discardLocalDraft() {
  draftAvailable.value = null
  try {
    localStorage.removeItem(draftKey())
  } catch {
    /* ignore */
  }
  toast('已丢弃本地草稿')
}

function autoSaveLocalDraft() {
  try {
    const key = draftKey()
    if (loading.value || saving.value || !dirty.value) {
      if (!loading.value && !draftAvailable.value) localStorage.removeItem(key)
      if (!draftAvailable.value) draftSavedAt.value = 0
      return
    }
    const savedAt = Date.now()
    localStorage.setItem(key, JSON.stringify({ ...draftFields(form), savedAt }))
    draftSavedAt.value = savedAt
  } catch {
    /* localStorage 不可用时静默降级 */
  }
}

const parentOptions = computed(() => {
  if (form.kind !== 'doc') return []
  const blocked = new Set()
  if (isEdit.value) {
    blocked.add(editingId.value)
    let changed = true
    while (changed) {
      changed = false
      parentItems.value.forEach((item) => {
        if (item.parentID && blocked.has(item.parentID) && !blocked.has(item.id)) {
          blocked.add(item.id)
          changed = true
        }
      })
    }
  }
  return parentItems.value.filter((item) => !blocked.has(item.id))
})

async function load({ signal } = {}) {
  loading.value = true
  try {
    const taxonomyReady = loadCategories()
    const [treeData, mine, seriesData] = await Promise.all([
      api.get('/doc-tree', undefined, { signal }),
      api.get('/me/docs', { kind: 'doc', pageSize: 50 }, { signal }),
      api.get('/me/series', undefined, { signal })
    ])
    await taxonomyReady
    if (signal?.aborted) return
    seriesOptions.value = seriesData.items || []
    api.get('/ai/status').then((data) => {
      aiEnabled.value = Boolean(data.enabled)
    }).catch(() => {
      aiEnabled.value = false
    })
    const map = new Map()
    ;[...treeData.items, ...mine.items].forEach((item) => map.set(item.id, item))
    parentItems.value = flattenTree(buildTree([...map.values()]))

    if (isEdit.value) {
      const data = await api.get(`/docs/${editingId.value}/edit`, undefined, { signal })
      if (signal?.aborted) return
      doc.value = data.doc
      form.kind = data.doc.kind
      form.title = data.doc.title
      form.abstract = data.doc.abstract || ''
      form.content = data.doc.content || ''
      form.tags = [...(data.doc.tags || [])]
      form.attachments = Array.isArray(data.doc.attachments) ? data.doc.attachments.map((item) => ({ ...item })) : []
      form.status = data.doc.status
      form.publishAt = data.doc.status === 'scheduled' && data.doc.publishAt ? toLocalInput(data.doc.publishAt) : ''
      form.parentID = data.doc.parentID ?? null
      form.categoryID = data.doc.categoryID ?? null
      form.seriesID = data.doc.seriesID ?? null
      form.seriesOrder = data.doc.seriesOrder || 0
      form.private = Boolean(data.doc.private)
      form.searchHidden = Boolean(data.doc.searchHidden)
      form.pinned = data.doc.pinned
      form.openComment = data.doc.openComment !== false
      form.sort = data.doc.sort || 0
    }
  } catch (err) {
    // 被更新的编辑对象取消的旧加载：静默丢弃，不弹错也不覆盖表单。
    if (err.aborted || signal?.aborted) return
    toastError(err)
    if (err.status === 403 || err.status === 404) router.replace('/me')
  } finally {
    if (!signal?.aborted) {
      loading.value = false
      savedSnapshot.value = snapshot()
      loadLocalDraft()
    }
  }
}

// editingId 快速切换时防止旧响应覆盖表单与 savedSnapshot。
const { run: guardedRun } = useGuardedAsync()
function reload() {
  return guardedRun(({ signal }) => load({ signal }))
}

function addTag() {
  const raw = tagInput.value.trim()
  if (!raw) return
  // 支持用逗号、顿号、分号、空格一次输入多个标签
  const parts = raw
    .split(/[、,，;；\s]+/)
    .map((item) => item.trim().replace(/^#+/, ''))
    .filter(Boolean)
  if (!parts.length) {
    tagInput.value = ''
    return
  }
  let added = 0
  for (const part of parts) {
    if (form.tags.length >= 6) {
      toast('最多添加 6 个标签')
      break
    }
    const value = part.slice(0, 16)
    if (!form.tags.some((tag) => tag.toLowerCase() === value.toLowerCase())) {
      form.tags.push(value)
      added += 1
    }
  }
  tagInput.value = ''
  if (!added && parts.length) {
    // 全是重复标签时也给出反馈，避免用户以为没生效
    toast('这些标签已经添加过了')
  }
}

function onTagKey(event) {
  if (event.key === ',' || event.key === '，' || event.key === '、' || event.key === ';' || event.key === '；') {
    event.preventDefault()
    addTag()
  }
  if (event.key === 'Backspace' && !tagInput.value && form.tags.length) {
    form.tags.pop()
  }
}

function onTagPaste(event) {
  const text = event.clipboardData?.getData('text') || ''
  if (!/[、,，;；\n]/.test(text)) return
  event.preventDefault()
  tagInput.value = `${tagInput.value}${text}`
  addTag()
}

function removeTag(tag) {
  form.tags = form.tags.filter((item) => item !== tag)
}

function wrap(before, after = '', placeholder = '文字') {
  const el = textarea.value
  if (!el) return
  const start = el.selectionStart
  const end = el.selectionEnd
  const selected = form.content.slice(start, end) || placeholder
  form.content = form.content.slice(0, start) + before + selected + after + form.content.slice(end)
  nextTick(() => {
    el.focus()
    el.setSelectionRange(start + before.length, start + before.length + selected.length)
  })
}

function prefix(marker) {
  const el = textarea.value
  if (!el) return
  const start = el.selectionStart
  const lineStart = form.content.lastIndexOf('\n', start - 1) + 1
  form.content = form.content.slice(0, lineStart) + marker + form.content.slice(lineStart)
  nextTick(() => {
    el.focus()
    el.setSelectionRange(start + marker.length, start + marker.length)
  })
}

function insertAtPosition(snippet, position = null) {
  const el = textarea.value
  if (!el) return
  const start = position === null ? el.selectionStart : position
  const end = position === null ? el.selectionEnd : position
  form.content = form.content.slice(0, start) + snippet + form.content.slice(end)
  nextTick(() => {
    el.focus()
    const pos = start + snippet.length
    el.setSelectionRange(pos, pos)
  })
}

function insertSnippet(snippet) {
  insertAtPosition(snippet)
}

function insertLink() {
  wrap('[', '](https://)', '链接文字')
}

async function uploadImages(fileList) {
  const images = Array.from(fileList || []).filter((file) => file.type.startsWith('image/'))
  if (!images.length || uploading.value) return
  const el = textarea.value
  const position = el ? el.selectionStart : form.content.length
  uploading.value = true
  try {
    const uploaded = []
    for (const file of images) {
      uploaded.push(await api.uploadImage(file))
    }
    const markdown = uploaded
      .map((image) => `![${(image.filename || '图片').replace(/[[\]]/g, '')}](${image.url})`)
      .join('\n\n')
    const before = position > 0 && form.content[position - 1] !== '\n' ? '\n\n' : ''
    const after = form.content[position] && form.content[position] !== '\n' ? '\n\n' : ''
    insertAtPosition(before + markdown + after, position)
    toast(`已插入 ${uploaded.length} 张图片`)
  } catch (err) {
    toastError(err)
  } finally {
    uploading.value = false
  }
}

function onFilePick(event) {
  const files = Array.from(event.target.files || [])
  event.target.value = ''
  uploadImages(files)
}

function onPaste(event) {
  const files = Array.from(event.clipboardData?.files || []).filter((file) => file.type.startsWith('image/'))
  if (!files.length) return
  event.preventDefault()
  uploadImages(files)
}

function onDrop(event) {
  const files = Array.from(event.dataTransfer?.files || []).filter((file) => file.type.startsWith('image/'))
  if (!files.length) return
  event.preventDefault()
  uploadImages(files)
}

function onDragOver(event) {
  if (Array.from(event.dataTransfer?.types || []).includes('Files')) {
    event.preventDefault()
  }
}

function onAttachmentPick(event) {
  const files = Array.from(event.target.files || [])
  event.target.value = ''
  uploadAttachments(files)
}

async function uploadAttachments(files) {
  if (!files.length || attachmentUploading.value) return
  if (form.attachments.length + files.length > 12) {
    toast('最多添加 12 个附件')
    return
  }
  attachmentUploading.value = true
  try {
    let added = 0
    for (const file of files) {
      if (form.attachments.length >= 12) break
      const item = await api.uploadAttachment(file)
      form.attachments.push({ ...item, kind: 'file' })
      added += 1
    }
    if (added) toast(`已添加 ${added} 个附件`)
  } catch (err) {
    toastError(err)
  } finally {
    attachmentUploading.value = false
  }
}

function addAttachmentLink() {
  const url = attachmentLink.url.trim()
  if (!url) {
    toast('请填写附件链接')
    return
  }
  if (!/^https?:\/\//i.test(url)) {
    toast('附件链接需要以 http:// 或 https:// 开头', 'error')
    return
  }
  let title = attachmentLink.title.trim()
  if (!title) {
    try {
      title = new URL(url).hostname
    } catch {
      title = '外部链接'
    }
  }
  if (form.attachments.length >= 12) {
    toast('最多添加 12 个附件')
    return
  }
  form.attachments.push({ kind: 'link', title, url, size: 0, mime: '' })
  attachmentLink.title = ''
  attachmentLink.url = ''
  attachmentLinkOpen.value = false
  toast('已添加链接附件')
}

function removeAttachment(index) {
  form.attachments.splice(index, 1)
}

function moveAttachment(index, delta) {
  const target = index + delta
  if (target < 0 || target >= form.attachments.length) return
  const list = [...form.attachments]
  ;[list[index], list[target]] = [list[target], list[index]]
  form.attachments = list
}

async function formatMarkdown() {
  if (!form.content.trim()) {
    toast('先写一点正文，再让 AI 排版')
    return
  }
  const ok = await confirmDialog({
    title: 'Markdown 排版',
    message: 'AI 会调整标题层级、空行、列表、代码围栏和链接语法，不改写正文。应用后可以点「撤销排版」恢复。',
    confirmText: '开始排版'
  })
  if (!ok) return
  markdownFormatting.value = true
  try {
    const data = await api.post('/admin/markdown/format', { content: form.content })
    if (!data.markdown || data.markdown === form.content) {
      toast('排版完成，没有需要调整的地方')
      return
    }
    markdownBackup.value = form.content
    form.content = data.markdown
    toast('Markdown 已排版，可点「撤销排版」恢复')
  } catch (err) {
    toastError(err)
  } finally {
    markdownFormatting.value = false
  }
}

function undoMarkdownFormat() {
  if (!markdownBackup.value) return
  form.content = markdownBackup.value
  markdownBackup.value = ''
  toast('已撤销排版')
}

async function aiAnalyze() {
  if (!form.content.trim()) {
    toast('先写一点正文，再让 AI 提炼')
    return
  }
  aiLoading.value = true
  try {
    const data = await api.post('/ai/analyze', { content: form.content, title: form.title })
    const changed = []
    if (!form.title.trim() && data.title) {
      form.title = data.title
      changed.push('标题')
    }
    if (!form.abstract.trim() && data.abstract) {
      form.abstract = data.abstract
      changed.push('摘要')
    }
    if (Array.isArray(data.tags) && data.tags.length) {
      let added = 0
      for (const tag of data.tags) {
        if (form.tags.length >= 6) break
        const value = String(tag).trim()
        if (!value) continue
        if (form.tags.some((item) => item.toLowerCase() === value.toLowerCase())) continue
        form.tags.push(value)
        added += 1
      }
      if (added) changed.push(`${added} 个标签`)
    }
    toast(changed.length ? `AI 已生成${changed.join('、')}` : 'AI 没有需要补充的内容')
  } catch (err) {
    toastError(err)
  } finally {
    aiLoading.value = false
  }
}

async function save(status = 'draft') {
  if (saving.value) return
  const title = form.title.trim()
  if (!title) {
    toast('请先填写标题')
    return
  }
  if ((status === 'published' || status === 'scheduled') && !form.content.trim()) {
    toast('发布前请先写正文')
    return
  }
  if (status === 'scheduled') {
    if (!form.publishAt) {
      toast('请选择定时发布时间')
      return
    }
    const when = new Date(form.publishAt)
    if (Number.isNaN(when.getTime())) {
      toast('定时发布时间格式不正确')
      return
    }
    if (form.status !== 'scheduled' && when.getTime() <= Date.now()) {
      toast('定时发布时间需晚于现在')
      return
    }
  }
  addTag()
  saving.value = status
  const payload = {
    kind: form.kind,
    title,
    abstract: form.abstract.trim(),
    content: form.content,
    tags: form.tags,
    attachments: form.attachments,
    status,
    publishAt: status === 'scheduled' && form.publishAt ? new Date(form.publishAt).toISOString() : null,
    parentID: form.kind === 'doc' && form.parentID ? Number(form.parentID) : null,
    categoryID: form.kind === 'article' && form.categoryID ? Number(form.categoryID) : null,
    seriesID: form.kind === 'article' && form.seriesID ? Number(form.seriesID) : null,
    seriesOrder: form.kind === 'article' ? Number(form.seriesOrder) || 0 : 0,
    private: form.kind === 'doc' ? form.private : false,
    searchHidden: form.kind === 'doc' ? form.searchHidden : false,
    pinned: form.pinned,
    openComment: form.openComment,
    sort: Number(form.sort) || 0
  }
  try {
    if (isEdit.value) {
      const data = await api.put(`/docs/${editingId.value}`, payload)
      doc.value = data.doc
      form.status = data.doc.status || status
      form.publishAt = data.doc.status === 'scheduled' && data.doc.publishAt ? toLocalInput(data.doc.publishAt) : ''
      savedSnapshot.value = snapshot()
      try {
        localStorage.removeItem(draftKey())
      } catch {
        /* ignore */
      }
      draftSavedAt.value = 0
      toast(form.status === 'scheduled' ? '已更新定时发布' : form.status === 'published' ? '已更新并保持发布' : '已转为草稿')
    } else {
      const data = await api.post('/docs', payload)
      form.status = data.doc.status || status
      form.publishAt = data.doc.status === 'scheduled' && data.doc.publishAt ? toLocalInput(data.doc.publishAt) : ''
      savedSnapshot.value = snapshot()
      try {
        localStorage.removeItem(draftKey())
      } catch {
        /* ignore */
      }
      draftSavedAt.value = 0
      toast(form.status === 'scheduled' ? `已安排在 ${scheduleText(form.publishAt)} 发布` : form.status === 'published' ? '已发布' : '草稿已保存')
      if (form.status === 'published') {
        router.push(`/${form.kind === 'doc' ? 'docs' : 'articles'}/${data.doc.id}`)
      } else {
        router.push({ path: '/me', query: { tab: form.kind === 'doc' ? 'docs' : 'articles' } })
      }
    }
    // 标题/标签/分类都可能随保存变化：交叉链接与分类标签缓存一并失效，下次访问重取。
    invalidateDocLinks()
    invalidateTaxonomy()
  } catch (err) {
    toastError(err)
  } finally {
    saving.value = ''
  }
}

function onRevisionRestored(restored) {
  doc.value = restored
  form.kind = restored.kind
  form.title = restored.title
  form.abstract = restored.abstract || ''
  form.content = restored.content || ''
  form.tags = [...(restored.tags || [])]
  form.status = restored.status
  form.publishAt = restored.status === 'scheduled' && restored.publishAt ? toLocalInput(restored.publishAt) : ''
  form.parentID = restored.parentID ?? null
  form.categoryID = restored.categoryID ?? null
  form.seriesID = restored.seriesID ?? null
  form.seriesOrder = restored.seriesOrder || 0
  form.private = Boolean(restored.private)
  form.searchHidden = Boolean(restored.searchHidden)
  form.pinned = restored.pinned
  form.openComment = restored.openComment !== false
  form.sort = restored.sort || 0
  savedSnapshot.value = snapshot()
  draftAvailable.value = null
  try {
    localStorage.removeItem(draftKey())
  } catch {
    /* ignore */
  }
  revisionOpen.value = false
  toast('已恢复历史版本')
}

function goBack() {
  if (isEdit.value) router.push(`/${form.kind === 'doc' ? 'docs' : 'articles'}/${editingId.value}`)
  else router.back()
}

onBeforeRouteLeave(() => {
  if (!dirty.value) return true
  return confirmDialog({ title: '离开编辑器？', message: '这篇内容还有未保存的修改，确定离开吗？', confirmText: '离开', cancelText: '继续编辑', danger: true })
})

function onBeforeUnload(event) {
  if (!dirty.value) return
  event.preventDefault()
  event.returnValue = ''
}

function onKeydown(event) {
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 's') {
    event.preventDefault()
    const next = form.status === 'scheduled' && form.publishAt ? 'scheduled' : form.status === 'published' ? 'published' : 'draft'
    save(next)
  }
}

watch(editingId, reload)

onMounted(() => {
  reload()
  autoSaveTimer = window.setInterval(autoSaveLocalDraft, 3000)
  window.addEventListener('keydown', onKeydown)
  window.addEventListener('beforeunload', onBeforeUnload)
})

onBeforeUnmount(() => {
  if (autoSaveTimer) window.clearInterval(autoSaveTimer)
  window.removeEventListener('keydown', onKeydown)
  window.removeEventListener('beforeunload', onBeforeUnload)
})
</script>

<template>
  <div class="page editor-page">
    <div class="container">
      <header class="editor-head">
        <div class="editor-head-left">
          <button class="icon-btn" type="button" aria-label="返回" @click="goBack">
            <Icon name="arrowLeft" :size="18" />
          </button>
          <div>
            <span class="eyebrow">{{ isEdit ? '编辑' : '创作' }}</span>
            <h1>{{ form.title || '未命名' }}</h1>
          </div>
        </div>
        <div class="editor-actions">
          <span class="editor-status" :class="[form.status, { dirty }]">{{ statusLabel }}</span>
          <button v-if="isEdit" class="btn btn-ghost btn-sm" type="button" @click="revisionOpen = true">历史版本</button>
          <button class="btn btn-ghost btn-sm" type="button" :disabled="Boolean(saving)" @click="save('draft')">
            {{ saving === 'draft' ? '保存中…' : '存为草稿' }}
          </button>
          <button class="btn btn-primary btn-sm" type="button" :disabled="Boolean(saving)" @click="save(publishAction)">
            {{ publishLabel }}
          </button>
        </div>
      </header>

      <div v-if="draftAvailable && !loading" class="draft-recover">
        <span><Icon name="clock" :size="15" /> 发现 {{ draftTime }} 自动保存的本地草稿</span>
        <button class="btn btn-primary btn-sm" type="button" @click="restoreLocalDraft">恢复草稿</button>
        <button class="btn btn-ghost btn-sm" type="button" @click="discardLocalDraft">丢弃</button>
      </div>

      <p v-if="loading" class="muted loading-line">正在准备编辑器…</p>

      <div v-else class="editor-shell" :class="{ 'fields-collapsed': fieldsCollapsed }">
        <aside class="editor-fields" :class="{ collapsed: fieldsCollapsed }">
          <button class="editor-fields-toggle" type="button" @click="toggleFields" :aria-expanded="!fieldsCollapsed">
            <Icon :name="fieldsCollapsed ? 'chevronRight' : 'chevronLeft'" :size="15" />
            <span>{{ fieldsCollapsed ? '展开设置' : '收起设置' }}</span>
          </button>
          <template v-if="!fieldsCollapsed">
          <div class="field">
            <label for="editor-title">标题</label>
            <input id="editor-title" v-model="form.title" class="title-input" maxlength="120" placeholder="给这篇内容一个名字" />
          </div>

          <div class="field">
            <label for="editor-abstract">摘要 <span class="hint">留空则自动截取正文</span></label>
            <textarea id="editor-abstract" v-model="form.abstract" rows="3" maxlength="500" placeholder="一句话说明它讲了什么…"></textarea>
          </div>

          <div class="field">
            <label>类型</label>
            <div class="segmented" :class="{ disabled: isEdit }">
              <button type="button" :class="{ active: form.kind === 'article' }" @click="!isEdit && (form.kind = 'article')">文章</button>
              <button type="button" :class="{ active: form.kind === 'doc' }" @click="!isEdit && (form.kind = 'doc')">文档</button>
            </div>
            <p class="hint">{{ form.kind === 'doc' ? '文档可以设置上级，组成左侧目录树。' : '文章按时间排列，出现在文章列表。' }}</p>
          </div>

          <div v-if="form.kind === 'article'" class="field">
            <div class="field-label-row">
              <label for="editor-category">分类 <span class="hint">可选</span></label>
              <button class="text-link" type="button" @click="categoryCreating = !categoryCreating">
                {{ categoryCreating ? '收起' : '+ 新建' }}
              </button>
            </div>
            <SelectBox id="editor-category" v-model="form.categoryID" :options="categoryOptions" placeholder="未分类" />
            <div v-if="categoryCreating" class="inline-create">
              <input v-model="categoryName" maxlength="16" placeholder="新分类名称" @keydown.enter.prevent="createCategoryInline" />
              <button class="btn btn-ghost btn-sm" type="button" :disabled="creatingCategory" @click="createCategoryInline">
                {{ creatingCategory ? '创建中…' : '添加' }}
              </button>
            </div>
          </div>

          <div v-if="form.kind === 'article'" class="form-row">
            <div class="field">
              <div class="field-label-row">
                <label for="editor-series">所属合集 <span class="hint">可选</span></label>
                <button class="text-link" type="button" @click="seriesCreating = !seriesCreating">
                  {{ seriesCreating ? '收起' : '+ 新建' }}
                </button>
              </div>
              <SelectBox id="editor-series" v-model="form.seriesID" :options="seriesSelectOptions" placeholder="不属于合集" />
              <div v-if="seriesCreating" class="inline-create">
                <input v-model="seriesTitle" maxlength="120" placeholder="新合集名称" @keydown.enter.prevent="createSeriesInline" />
                <button class="btn btn-ghost btn-sm" type="button" :disabled="creatingSeries" @click="createSeriesInline">
                  {{ creatingSeries ? '创建中…' : '添加' }}
                </button>
              </div>
            </div>
            <div class="field">
              <label for="editor-series-order">合集内排序</label>
              <input id="editor-series-order" v-model.number="form.seriesOrder" type="number" min="0" :disabled="!form.seriesID" />
            </div>
          </div>

          <div class="field">
            <label>标签 <span class="hint">最多 6 个</span></label>
            <div class="tag-editor">
              <span v-for="tag in form.tags" :key="tag" class="tag">
                {{ tag }}
                <button type="button" aria-label="移除标签" @click="removeTag(tag)">
                  <Icon name="close" :size="12" />
                </button>
              </span>
              <input
                v-model="tagInput"
                maxlength="200"
                placeholder="回车或逗号添加，可一次粘贴多个"
                @keydown.enter.prevent="addTag"
                @keydown="onTagKey"
                @paste="onTagPaste"
                @blur="addTag"
              />
            </div>
          </div>

          <div class="field attachment-field">
            <div class="field-label-row">
              <label>附件 <span class="hint">最多 12 个</span></label>
              <button class="text-link" type="button" @click="attachmentLinkOpen = !attachmentLinkOpen">
                {{ attachmentLinkOpen ? '收起链接' : '+ 添加链接' }}
              </button>
            </div>
            <div v-if="form.attachments.length" class="attachment-editor-list">
              <div v-for="(item, index) in form.attachments" :key="`${item.kind}-${item.url}-${index}`" class="attachment-editor-row">
                <span class="attachment-editor-icon">
                  <Icon :name="item.kind === 'link' ? 'link' : 'cloud'" :size="15" />
                </span>
                <span class="attachment-editor-main">
                  <strong>{{ item.title }}</strong>
                  <small>{{ item.kind === 'link' ? '外部链接' : formatBytes(item.size) }}</small>
                </span>
                <span class="attachment-editor-actions">
                  <button type="button" title="上移" :disabled="index === 0" @click="moveAttachment(index, -1)">↑</button>
                  <button type="button" title="下移" :disabled="index === form.attachments.length - 1" @click="moveAttachment(index, 1)">↓</button>
                  <button type="button" title="移除" @click="removeAttachment(index)">×</button>
                </span>
              </div>
            </div>
            <div class="attachment-editor-actions-row">
              <button class="btn btn-ghost btn-sm" type="button" :disabled="attachmentUploading" @click="attachmentInput?.click()">
                {{ attachmentUploading ? '上传中…' : '上传文件' }}
              </button>
              <span class="hint">PDF、Office、压缩包、Markdown、图片等</span>
            </div>
            <div v-if="attachmentLinkOpen" class="attachment-link-form">
              <input v-model="attachmentLink.title" maxlength="120" placeholder="链接名称（留空用域名）" />
              <input v-model="attachmentLink.url" placeholder="https://..." @keydown.enter.prevent="addAttachmentLink" />
              <button class="btn btn-primary btn-sm" type="button" @click="addAttachmentLink">添加</button>
            </div>
            <p v-if="form.attachments.length" class="hint">附件会显示在正文末尾，可拖动排序或删除。</p>
          </div>

          <div class="field">
            <label for="editor-publish-at">定时发布 <span class="hint">可选</span></label>
            <input id="editor-publish-at" v-model="form.publishAt" type="datetime-local" :min="minPublishAt" />
            <p v-if="form.publishAt && form.status !== 'published'" class="hint">
              点击「{{ form.status === 'scheduled' ? '更新定时' : '定时发布' }}」后，内容会在 {{ scheduleText(form.publishAt) }} 自动公开。
            </p>
            <p v-else class="hint">留空则点击发布时立即公开。</p>
          </div>

          <template v-if="form.kind === 'doc'">
            <div class="field">
              <label for="editor-parent">上级文档</label>
              <SelectBox id="editor-parent" v-model="form.parentID" :options="parentSelectOptions" placeholder="无（顶级文档）" />
            </div>
            <div class="form-row">
              <div class="field">
                <label for="editor-sort">同级排序</label>
                <input id="editor-sort" v-model.number="form.sort" type="number" min="0" />
              </div>
              <label class="checkbox">
                <input v-model="form.pinned" type="checkbox" />
                置顶
              </label>
            </div>
            <label class="checkbox">
              <input v-model="form.private" type="checkbox" />
              私密文档（只有自己可见）
            </label>
            <p v-if="form.private" class="hint">保存后只有你（和超级管理员）能在列表、目录和详情中看到。</p>
            <p v-else-if="parentPrivate" class="hint">上级文档是私密文档，这篇文档也会按私密处理。</p>
            <label class="checkbox">
              <input v-model="form.searchHidden" type="checkbox" />
              在搜索和文档列表中隐藏（仅作为目录节点）
            </label>
            <p v-if="form.searchHidden" class="hint">不会出现在全站搜索、AI 检索和公开文档列表里，但目录树和详情页仍然正常显示。</p>
          </template>
          <label v-else class="checkbox">
            <input v-model="form.pinned" type="checkbox" />
            在列表中置顶
          </label>

          <label class="checkbox">
            <input v-model="form.openComment" type="checkbox" />
            允许读者评论
          </label>

          <div class="editor-note">
            <Icon name="info" :size="15" />
            <span>封面与头像由代码生成，不支持上传。正文图片可以直接粘贴、拖拽，或点工具栏的「图片」上传。</span>
          </div>
          </template>
        </aside>

        <div class="editor-main">
          <div class="editor-cover">
            <div class="editor-cover-head">
              自动封面
              <span>由标题、摘要、标签与分类生成，随内容更新</span>
            </div>
            <CoverImage
              :seed="coverSeed"
              :title="form.title"
              :abstract="form.abstract"
              :tags="form.tags"
              :category="coverCategory"
              :kind="form.kind"
            />
          </div>

          <div class="editor-toolbar">
            <button type="button" title="二级标题" @click="prefix('## ')">H2</button>
            <button type="button" title="三级标题" @click="prefix('### ')">H3</button>
            <button type="button" title="加粗" @click="wrap('**', '**', '重点')"><strong>B</strong></button>
            <button type="button" title="斜体" @click="wrap('*', '*', '斜体')"><em>I</em></button>
            <button type="button" title="引用" @click="prefix('> ')">❝</button>
            <button type="button" title="行内代码" @click="wrap('`', '`', '代码')">&lt;/&gt;</button>
            <button type="button" title="链接" @click="insertLink">链接</button>
            <button type="button" title="上传图片（也支持粘贴、拖拽）" :disabled="uploading" @click="fileInput?.click()">
              {{ uploading ? '上传中…' : '图片' }}
            </button>
            <button v-if="aiEnabled" type="button" title="根据正文生成标题、摘要和标签" :disabled="aiLoading" @click="aiAnalyze">
              {{ aiLoading ? '思考中…' : 'AI 摘要' }}
            </button>
            <button type="button" title="用 AI 整理 Markdown 语法和标题层级" :disabled="markdownFormatting" @click="formatMarkdown">
              {{ markdownFormatting ? '排版中…' : 'Markdown 排版' }}
            </button>
            <button v-if="markdownBackup" type="button" class="preview-toggle" title="撤销上一次 AI 排版" @click="undoMarkdownFormat">撤销排版</button>
            <button type="button" title="无序列表" @click="prefix('- ')">列表</button>
            <button type="button" title="代码块" @click="insertSnippet('\n```go\n\n```\n')">代码块</button>
            <button type="button" title="分割线" @click="insertSnippet('\n\n---\n\n')">分割线</button>
            <span class="toolbar-spacer"></span>
            <button type="button" class="preview-toggle" @click="preview = !preview">{{ preview ? '隐藏预览' : '显示预览' }}</button>
          </div>

          <div class="editor-split" :class="{ 'no-preview': !preview }">
            <textarea
              ref="textarea"
              v-model="form.content"
              class="editor-input"
              placeholder="用 Markdown 开始写作。&#10;&#10;## 一个小标题&#10;&#10;先写下第一句，再慢慢修改。图片可以直接粘贴或拖进来。"
              @paste="onPaste"
              @drop="onDrop"
              @dragover="onDragOver"
            ></textarea>
            <div v-if="preview" class="editor-preview">
              <MarkdownView :source="form.content" />
            </div>
          </div>

          <input
            ref="fileInput"
            class="hidden-file"
            type="file"
            accept="image/jpeg,image/png,image/gif,image/webp"
            multiple
            @change="onFilePick"
          />
          <input
            ref="attachmentInput"
            class="hidden-file"
            type="file"
            multiple
            @change="onAttachmentPick"
          />

          <div class="editor-foot">
            <span>{{ wordCount }} 字<template v-if="autoSavedTime"> · 本地草稿已自动保存 {{ autoSavedTime }}</template></span>
            <span>支持 Markdown · 图片可粘贴/拖拽 · Ctrl/⌘ + S 保存草稿</span>
          </div>
        </div>
      </div>
      <RevisionHistory v-if="revisionOpen" :doc-id="editingId" @close="revisionOpen = false" @restored="onRevisionRestored" />
    </div>
  </div>
</template>
