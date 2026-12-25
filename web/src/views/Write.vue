<script setup>
import { computed, nextTick, defineAsyncComponent, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { prepareEditorRefresh } from '../composables/useVersionCheck'
import { createDraftStorage } from './write/draftStorage'
import { api } from '../api/client'
import { confirmDialog } from '../stores/confirm'
import { auth } from '../stores/auth'
import { toast, toastError } from '../stores/toast'
import { invalidate as invalidateTaxonomy, loadCategories } from '../stores/taxonomy'
import { invalidateDocLinks } from '../composables/useDocLinks'
import { buildTree, flattenTree } from '../utils/tree'
import { WRITABLE_KINDS, kindDetailPath, kindLabel, kindListPath } from '../utils/kinds'
import Icon from '../components/Icon.vue'
const RevisionHistory = defineAsyncComponent(() => import('../components/RevisionHistory.vue'))
import { dateTimeShort, timeAgo } from '../utils/format'
import { usePageMeta } from '../composables/usePageMeta'
import { useGuardedAsync } from '../composables/useRequest'
import EditorPane from './write/EditorPane.vue'
import SettingsSidebar from './write/SettingsSidebar.vue'
import { contentError, contentFields, flushTagInput, toLocalInput } from './write/shared'
import '../styles/pages/write.css'
import '../styles/pages/site-misc.css'
import '../styles/pages/admin.css'
import '../styles/pages/ask.css'

const route = useRoute()
const router = useRouter()

usePageMeta(() => ({ title: '写作', description: '知微编辑器', noindex: true }))

const form = reactive({
  kind: WRITABLE_KINDS.includes(route.query.kind) ? route.query.kind : 'article',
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

const WriteImport = defineAsyncComponent(() => import('./WriteImport.vue'))
const importing = ref(route.query.import === '1' && !route.params.id)
const importPanel = ref(null)
const importTrigger = ref(null)

function closeImport() {
  importing.value = false
  if (route.query.import) {
    const query = { ...route.query }
    delete query.import
    router.replace({ query })
  }
  nextTick(() => importTrigger.value?.focus())
}

function insertImport(data) {
  Object.assign(form, data)
  tagsUI.input = ''
  closeImport()
  nextTick(() => document.querySelector('.editor-input')?.focus())
}

const tagsUI = reactive({ input: '' })
const doc = ref(null)
const parentItems = ref([])
const seriesOptions = ref([])
const loading = ref(true)
const saving = ref('')
const aiEnabled = ref(false)
const savedSnapshot = ref('')
const draftAvailable = ref(null)
const revisionOpen = ref(false)
const draftSavedAt = ref(0)
const narrowEditor = window.matchMedia('(max-width: 900px)')
const compact = ref(narrowEditor.matches)
const folded = ref(readStoredFlag('folio.editor.fieldsCollapsed'))
const mobileFolded = ref(true)
const fieldsCollapsed = computed({
  get: () => compact.value ? mobileFolded.value : folded.value,
  set(value) {
    if (compact.value) mobileFolded.value = value
    else folded.value = value
  }
})
function syncLayout() {
  compact.value = narrowEditor.matches
}
const editorPane = ref(null)
const sidebar = ref(null)
const drafts = createDraftStorage()
let autoSaveTimer = null
let prepared = ''
let composing = false
let owner = null

// readStoredFlag 读取本地保存的开关状态。
function readStoredFlag(key) {
  try {
    return localStorage.getItem(key) === '1'
  } catch {
    return false
  }
}

// toggleFields 切换写作辅助字段的显示。
function toggleFields() {
  fieldsCollapsed.value = !fieldsCollapsed.value
  if (compact.value) return
  try {
    localStorage.setItem('folio.editor.fieldsCollapsed', fieldsCollapsed.value ? '1' : '0')
  } catch {
    /* 隐私模式可能不可用 */
  }
}

const editingId = computed(() => (route.params.id ? Number(route.params.id) : 0))
// 已发布内容的未落地改稿（来自后端 draft* 字段）。
const pendingDraft = ref(null)
// 进入页面时看到的内容版本：更新时回传，用于检测「编辑期间别人改过」。
const baselineUpdatedAt = ref('')
const isEdit = computed(() => Boolean(editingId.value))
const publishAction = computed(() => (form.publishAt && form.status !== 'published' ? 'scheduled' : 'published'))
const statusLabel = computed(() => {
  if (dirty.value) return '未保存'
  // 线上已发布、但还压着一份未落地的改稿：让作者一眼看出"线上不是正在改的这一版"。
  if (pendingDraft.value && form.status === 'published') return '已发布 · 改稿待更新'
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
// snapshot 生成当前草稿用于变更比较。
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
const draftTime = computed(() => timeAgo(draftAvailable.value?.savedAt))
const autoSavedTime = computed(() => timeAgo(draftSavedAt.value))

// draftKey 生成当前草稿的本地存储键。
function draftKey() {
  return editingId.value ? `folio.draft:${owner}:${editingId.value}` : `folio.draft:${owner}:new:${form.kind}`
}

// draftFields 收集需要写入本地草稿的字段。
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

// loadLocalDraft 读取并解析本地暂存草稿。
function loadLocalDraft() {
  try {
    const raw = localStorage.getItem(draftKey())
    if (!raw) return
    drafts.claim(draftKey(), raw)
    const data = JSON.parse(raw)
    if (!data || !data.savedAt) {
      drafts.clear(draftKey())
      return
    }
    if (isEdit.value && doc.value) {
      const serverTime = new Date(doc.value.updatedAt).getTime()
      if (Number(data.savedAt) < serverTime) {
        drafts.clear(draftKey())
        return
      }
    }
    if (!data.tagInput && JSON.stringify(draftFields(data)) === snapshot()) {
      drafts.clear(draftKey())
      return
    }
    draftAvailable.value = { ...draftFields(data), savedAt: data.savedAt, tagInput: data.tagInput }
  } catch {
    // 存储被禁用或数据损坏时保留原文。
  }
}

// restoreLocalDraft 将本地草稿恢复到编辑器。
function restoreLocalDraft() {
  if (importing.value) closeImport()
  if (!draftAvailable.value) return
  Object.assign(form, draftFields(draftAvailable.value))
  tagsUI.input = draftAvailable.value.tagInput || ''
  draftAvailable.value = null
  toast('已恢复本地草稿，记得保存')
}

// discardLocalDraft 丢弃本地暂存草稿。
function discardLocalDraft() {
  draftAvailable.value = null
  drafts.clear(draftKey())
  toast('已丢弃本地草稿')
}

const hasChanges = computed(() => dirty.value || Boolean(tagsUI.input))

// 仅表单内容发生变化时重新序列化，长文空闲时不重复写入。
const localDraft = computed(() => {
  const savedAt = Date.now()
  return { raw: JSON.stringify({ ...draftFields(form), tagInput: tagsUI.input, savedAt }), savedAt }
})

function autoSaveLocalDraft() {
  if (loading.value || saving.value || draftAvailable.value || !owner || owner !== auth.user?.id) return
  try {
    if (!hasChanges.value) {
      if (draftSavedAt.value) drafts.clear(draftKey())
      draftSavedAt.value = 0
      return
    }
    const { raw, savedAt } = localDraft.value
    drafts.write(draftKey(), raw)
    draftSavedAt.value = savedAt
  } catch {
    draftSavedAt.value = 0
  }
}

// 标签页备份按账号和写作地址隔离。切换文章/文档类型后，URL 仍可能是 /write。
function refreshKey() {
  return `folio.refresh:${owner}:${route.fullPath}`
}

function prepareRefresh() {
  if (loading.value || saving.value || importing.value || composing || revisionOpen.value ||
      editorPane.value?.busy || sidebar.value?.busy || !owner || owner !== auth.user?.id) {
    toast('请先完成当前编辑或上传，再刷新页面')
    return false
  }
  if (draftAvailable.value) {
    toast('请先处理待恢复的本地草稿')
    return false
  }
  if (!hasChanges.value) return true
  try {
    const { raw } = localDraft.value
    drafts.write(draftKey(), raw)
    const backup = JSON.stringify({ raw, baseline: baselineUpdatedAt.value })
    sessionStorage.setItem(refreshKey(), backup)
    if (sessionStorage.getItem(refreshKey()) !== backup) throw new Error('备份校验失败')
    prepared = raw
    return true
  } catch {
    toast('无法安全备份，已取消刷新。请检查可用空间和其他写作窗口', 'error')
    return false
  }
}

function restoreRefresh() {
  try {
    const backup = sessionStorage.getItem(refreshKey())
    if (!backup) return false
    const { raw, baseline } = JSON.parse(backup)
    const data = JSON.parse(raw)
    if (!data.savedAt || !WRITABLE_KINDS.includes(data.kind)) return false
    Object.assign(form, draftFields(data))
    tagsUI.input = data.tagInput || ''
    baselineUpdatedAt.value = baseline
    drafts.claim(draftKey(), raw)
    draftSavedAt.value = data.savedAt
    sessionStorage.removeItem(refreshKey())
    toast('已恢复刷新前的草稿')
    return true
  } catch {
    return false
  }
}

function onVisibilityChange() {
  if (document.hidden && !prepared) autoSaveLocalDraft()
}

// load 加载待编辑文档或初始化新文档。
async function load({ signal } = {}) {
  loading.value = true
  owner = auth.user?.id
  let loaded = false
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
      baselineUpdatedAt.value = data.doc.updatedAt || ''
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
      // 已发布内容若存在未发布的改稿缓冲：默认把缓冲放回编辑器继续编辑，
      // 线上正文不受影响；同样用编辑器里的「更新并发布」才会真正上线。
      if (data.doc.draftUpdatedAt) {
        pendingDraft.value = {
          title: data.doc.draftTitle || '',
          abstract: data.doc.draftAbstract || '',
          content: data.doc.draftContent || '',
          tags: data.doc.draftTags || [],
          updatedAt: data.doc.draftUpdatedAt
        }
        form.title = pendingDraft.value.title || form.title
        form.abstract = pendingDraft.value.abstract
        form.content = pendingDraft.value.content
        form.tags = [...pendingDraft.value.tags]
        toast('已载入未发布的改稿草稿；线上仍是上次发布的版本')
      }
    }
    loaded = true
  } catch (err) {
    // 被更新的编辑对象取消的旧加载：静默丢弃，不弹错也不覆盖表单。
    if (err.aborted || signal?.aborted) return
    toastError(err)
    if (err.status === 403 || err.status === 404) router.replace('/me')
  } finally {
    if (!signal?.aborted) {
      loading.value = false
      savedSnapshot.value = snapshot()
      if (loaded && !restoreRefresh()) loadLocalDraft()
      if (route.query.attachments === '1' && isEdit.value) {
        fieldsCollapsed.value = false
        await nextTick()
        document.querySelector('.attachment-field button')?.focus()
      }
    }
  }
}

// editingId 快速切换时防止旧响应覆盖表单与 savedSnapshot。
const { run: guardedRun } = useGuardedAsync()
// reload 重新加载当前文档内容。
function reload() {
  return guardedRun(({ signal }) => load({ signal }))
}


// save 保存文档并处理发布状态。
async function save(status = 'draft') {
  if (saving.value) return
  if (sidebar.value?.uploading) {
    toast('附件仍在上传，请等待完成或取消上传后再保存')
    return
  }
  const title = form.title.trim()
  const problem = contentError(form, status)
  if (problem) {
    toast(problem)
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
  flushTagInput(form, tagsUI)
  saving.value = status
  const payload = {
    ...contentFields(form, status),
    title,
    content: form.content,
    attachments: form.attachments,
    publishAt: status === 'scheduled' && form.publishAt ? new Date(form.publishAt).toISOString() : null,
    seriesID: form.kind === 'article' && form.seriesID ? Number(form.seriesID) : null,
    seriesOrder: form.kind === 'article' ? Number(form.seriesOrder) || 0 : 0,
    private: form.kind === 'doc' ? form.private : false,
    pinned: form.pinned,
    openComment: form.openComment,
    sort: Number(form.sort) || 0,
    // 已发布的已有内容：传回打开时的版本，服务端不一致直接 409，不静默覆盖别人。
    expectedUpdatedAt: isEdit.value ? baselineUpdatedAt.value || undefined : undefined
  }
  // 已发布内容再次编辑：除非本次明确要「更新并发布/定时」，否则只写改稿缓冲，
  // 线上正文不变。这样改错字、手机补一句都不会直接生效。
  const publishesNow = status === 'published' || status === 'scheduled'
  const draftOnly = isEdit.value && form.status === 'published' && !publishesNow
  if (draftOnly) payload.draftOnly = true
  try {
    if (isEdit.value) {
      const data = await api.put(`/docs/${editingId.value}`, payload)
      doc.value = data.doc
      if (data.draftSaved) {
        pendingDraft.value = {
          title: form.title,
          abstract: form.abstract,
          content: form.content,
          tags: [...form.tags],
          updatedAt: data.doc.draftUpdatedAt
        }
        savedSnapshot.value = snapshot()
        drafts.clear(draftKey())
        draftSavedAt.value = 0
        toast('改稿已保存为草稿，线上仍是上一版；点「更新并发布」才会生效')
        return
      }
      pendingDraft.value = null
      baselineUpdatedAt.value = data.doc.updatedAt || baselineUpdatedAt.value
      form.status = data.doc.status || status
      form.publishAt = data.doc.status === 'scheduled' && data.doc.publishAt ? toLocalInput(data.doc.publishAt) : ''
      savedSnapshot.value = snapshot()
      drafts.clear(draftKey())
      draftSavedAt.value = 0
      toast(form.status === 'scheduled' ? '已更新定时发布' : form.status === 'published' ? '已更新并保持发布' : '已转为草稿')
    } else {
      const data = await api.post('/docs', payload)
      form.status = data.doc.status || status
      form.publishAt = data.doc.status === 'scheduled' && data.doc.publishAt ? toLocalInput(data.doc.publishAt) : ''
      savedSnapshot.value = snapshot()
      drafts.clear(draftKey())
      draftSavedAt.value = 0
      toast(form.status === 'scheduled' ? `已安排在 ${dateTimeShort(form.publishAt)} 发布` : form.status === 'published' ? '已发布' : '草稿已保存')
      if (form.status === 'published') {
        // 发布后跳该 kind 的落地面：文章/文档去详情，问答去各自列表页。
        router.push(kindDetailPath(form.kind, data.doc.id))
      } else if (form.kind === 'article' || form.kind === 'doc') {
        router.push({ name: 'admin', query: { tab: 'content', mine: '1', kind: form.kind } })
      } else {
        // 资源型的草稿在公开列表里看不到，回后台内容管理（按 kind 可筛）继续编辑。
        router.push({ path: '/admin', query: { tab: 'content' } })
      }
    }
    // 标题/标签/分类都可能随保存变化：交叉链接与分类标签缓存一并失效，下次访问重取。
    invalidateDocLinks()
    invalidateTaxonomy()
  } catch (err) {
    if (err.status === 409) {
      toast('这篇内容在你编辑期间已被更新：请复制你的修改，刷新后再粘贴，避免覆盖别人的改动', 'error')
    } else {
      toastError(err)
    }
  } finally {
    saving.value = ''
  }
}

// onSeriesCreated 将新建系列选入当前文档。
function onSeriesCreated(series) {
  seriesOptions.value.unshift(series)
}

// onRevisionRestored 恢复历史版本后刷新编辑状态。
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
  drafts.clear(draftKey())
  revisionOpen.value = false
  toast('已恢复历史版本')
}

// goBack 返回写作前的页面。
function goBack() {
  // 资源型 kind 没有单篇地址：编辑完退出回它的列表页，别落到 /articles/:id 上被守卫弹走。
  if (isEdit.value) router.push(kindDetailPath(form.kind, editingId.value))
  else router.back()
}

onBeforeRouteLeave(() => {
  if (importPanel.value?.busy) return false
  if (sidebar.value?.uploading) {
    return confirmDialog({
      title: '附件仍在上传',
      message: hasChanges.value ? '离开会中断上传，未保存的修改也可能丢失。' : '离开会中断本次上传。',
      confirmText: '中断并离开', cancelText: '继续上传', danger: true
    })
  }
  if (!hasChanges.value) return true
  return confirmDialog({ title: '离开编辑器？', message: '这篇内容还有未保存的修改，确定离开吗？', confirmText: '离开', cancelText: '继续编辑', danger: true })
})

// onBeforeUnload 在离开页面前提示未保存修改。
function onBeforeUnload(event) {
  if (!sidebar.value?.uploading && (!hasChanges.value || (prepared && prepared === localDraft.value.raw))) return
  autoSaveLocalDraft()
  event.preventDefault()
  event.returnValue = ''
}

// onKeydown 处理写作页的保存等快捷键。
function onKeydown(event) {
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 's') {
    event.preventDefault()
    if (importing.value) return
    const next = form.status === 'scheduled' && form.publishAt ? 'scheduled' : form.status === 'published' ? 'published' : 'draft'
    save(next)
  }
}

watch(editingId, reload)

onMounted(() => {
  narrowEditor.addEventListener('change', syncLayout)
  reload()
  prepareEditorRefresh.value = prepareRefresh
  document.addEventListener('visibilitychange', onVisibilityChange)
  autoSaveTimer = window.setInterval(autoSaveLocalDraft, 3000)
  window.addEventListener('keydown', onKeydown)
  window.addEventListener('beforeunload', onBeforeUnload)
})

onBeforeUnmount(() => {
  narrowEditor.removeEventListener('change', syncLayout)
  if (prepareEditorRefresh.value === prepareRefresh) prepareEditorRefresh.value = null
  document.removeEventListener('visibilitychange', onVisibilityChange)
  if (autoSaveTimer) window.clearInterval(autoSaveTimer)
  window.removeEventListener('keydown', onKeydown)
  window.removeEventListener('beforeunload', onBeforeUnload)
})
</script>

<template>
  <div class="page editor-page">
    <div class="container">
      <header v-show="!importing || draftAvailable || loading" class="editor-head">
        <div class="editor-head-left">
          <button class="icon-btn" type="button" aria-label="返回" @click="goBack">
            <Icon name="arrowLeft" :size="18" />
          </button>
          <div>
            <h1 v-if="compact">{{ isEdit ? '编辑' : '新建' }}{{ form.kind === 'doc' ? '文档' : '文章' }}</h1>
            <h1 v-else>{{ form.title || (form.kind === 'doc' ? '新建文档' : '新建文章') }}</h1>
          </div>
        </div>
        <div class="editor-actions">
          <button v-if="!isEdit" ref="importTrigger" class="btn btn-ghost btn-sm" type="button"
            :disabled="loading || Boolean(saving) || dirty || Boolean(draftAvailable)"
            :title="dirty || draftAvailable ? '请先处理当前草稿' : '导入 Markdown 或 ZIP'" @click="importing = true">导入</button>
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

      <div v-if="pendingDraft && !dirty && form.status === 'published'" class="draft-recover">
        <span><Icon name="clock" :size="15" /> 线上仍是上一版；当前有未更新的改稿</span>
        <button class="btn btn-primary btn-sm" type="button" :disabled="Boolean(saving)" @click="save('published')">
          更新并发布
        </button>
      </div>

      <div v-if="draftAvailable && !loading" class="draft-recover">
        <span><Icon name="clock" :size="15" /> 发现 {{ draftTime }} 自动保存的本地草稿</span>
        <button class="btn btn-primary btn-sm" type="button" @click="restoreLocalDraft">恢复草稿</button>
        <button class="btn btn-ghost btn-sm" type="button" @click="discardLocalDraft">丢弃</button>
      </div>

      <p v-if="loading" class="muted loading-line">正在准备编辑器…</p>

      <WriteImport v-else-if="importing && !draftAvailable" ref="importPanel" :docs="parentItems" :kind="form.kind" :parent-i-d="form.parentID" @insert="insertImport" @close="closeImport" />
      <div v-else class="editor-shell" @compositionstart="composing = true" @compositionend="composing = false" :class="{ 'fields-collapsed': fieldsCollapsed }">
        <SettingsSidebar ref="sidebar"
          :form="form"
          :is-edit="isEdit"
          :editing-id="editingId"
          :parent-items="parentItems"
          :series-options="seriesOptions"
          :tags-ui="tagsUI"
          :compact="compact"
          :collapsed="fieldsCollapsed"
          @toggle="toggleFields"
          @series-created="onSeriesCreated"
        />

        <EditorPane ref="editorPane" :form="form" :ai-enabled="aiEnabled" :auto-saved-time="autoSavedTime" />
      </div>
      <RevisionHistory v-if="revisionOpen" :doc-id="editingId" @close="revisionOpen = false" @restored="onRevisionRestored" />
    </div>
  </div>
</template>
