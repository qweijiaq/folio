<script setup>
// 编辑器主区：自动封面、Markdown 工具栏、正文输入 + 实时预览、图片上传、
// AI 摘要 / Markdown 排版。契约：form 是壳层的 reactive 表单引用，正文与
// 标题/摘要/标签就地修改；aiEnabled 由壳层 load() 拉取（保持原请求时机）；
// coverSeed/autoSavedTime 是壳层派生展示值，只读。
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import { confirmDialog } from '../../stores/confirm'
import CoverImage from '../../components/CoverImage.vue'
import MarkdownView from '../../components/MarkdownView.vue'
import { categories } from '../../stores/taxonomy'

const props = defineProps({
  form: { type: Object, required: true },
  aiEnabled: { type: Boolean, default: false },
  coverSeed: { type: [Number, String], default: 0 },
  autoSavedTime: { type: String, default: '' }
})

const textarea = ref(null)
const fileInput = ref(null)
const preview = ref(true)
const uploading = ref(false)
const aiLoading = ref(false)
const markdownFormatting = ref(false)
const markdownBackup = ref('')

const form = props.form
const wordCount = computed(() => (form.content || '').replace(/\s/g, '').length)

// ── 撤销/重做栈 ───────────────────────────────────────────────
// 旧实现误操作只能靠整篇历史版本回滚。这里做基于输入的合并式撤销：
// 连续在 500ms 内敲的字合并成一步，避免每个字符一步、栈瞬间见底。
const UNDO_LIMIT = 80
const undoStack = ref([])
const redoStack = ref([])
let lastPushAt = 0
let pushingSelf = false

function pushUndo(value) {
  const now = Date.now()
  const merged = now - lastPushAt < 500
  lastPushAt = now
  if (merged && undoStack.value.length) {
    // 合并窗口内只更新栈顶为「这段输入开始前」的内容，不追加新步。
    return
  }
  if (undoStack.value[undoStack.value.length - 1] === value) return
  undoStack.value.push(value)
  if (undoStack.value.length > UNDO_LIMIT) undoStack.value.shift()
  redoStack.value = []
}

watch(
  () => form.content,
  (next, prev) => {
    if (pushingSelf) return
    pushUndo(prev ?? '')
  }
)

const canUndo = computed(() => undoStack.value.length > 0)
const canRedo = computed(() => redoStack.value.length > 0)

function undo() {
  if (!undoStack.value.length) return
  const prev = undoStack.value.pop()
  redoStack.value.push(form.content)
  pushingSelf = true
  form.content = prev
  nextTick(() => {
    pushingSelf = false
  })
}

function redo() {
  if (!redoStack.value.length) return
  const next = redoStack.value.pop()
  undoStack.value.push(form.content)
  pushingSelf = true
  form.content = next
  nextTick(() => {
    pushingSelf = false
  })
}

function onEditorKeydown(event) {
  const mod = event.metaKey || event.ctrlKey
  if (!mod) return
  if (event.key.toLowerCase() === 'z' && !event.shiftKey) {
    event.preventDefault()
    undo()
  } else if ((event.key.toLowerCase() === 'z' && event.shiftKey) || event.key.toLowerCase() === 'y') {
    event.preventDefault()
    redo()
  }
}

// ── 预览渲染节流 ──────────────────────────────────────────────
// 旧实现每敲一个字整篇重渲 markdown（highlight.js + 表格/代码块插件全跑一遍）。
// 这里把「预览源」与「输入」解耦：输入后 160ms 才刷新预览，且预览隐藏时完全不渲染。
const previewSource = ref(form.content || '')
let previewTimer = 0
watch(
  () => form.content,
  (value) => {
    if (!preview.value) return
    if (previewTimer) clearTimeout(previewTimer)
    previewTimer = setTimeout(() => {
      previewTimer = 0
      previewSource.value = value
    }, 160)
  }
)
watch(preview, (visible) => {
  if (visible) previewSource.value = form.content || ''
})

onBeforeUnmount(() => {
  if (previewTimer) clearTimeout(previewTimer)
})
const coverCategory = computed(
  () => categories.value.find((item) => String(item.id) === String(form.categoryID))?.name || ''
)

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
</script>

<template>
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
      <button
        type="button"
        class="preview-toggle"
        :disabled="!canUndo"
        title="撤销（Ctrl/Cmd+Z）"
        @click="undo"
      >
        撤销
      </button>
      <button
        type="button"
        class="preview-toggle"
        :disabled="!canRedo"
        title="重做（Ctrl/Cmd+Shift+Z）"
        @click="redo"
      >
        重做
      </button>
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
        @keydown="onEditorKeydown"
      ></textarea>
      <div v-if="preview" class="editor-preview">
        <MarkdownView :source="previewSource" />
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

    <div class="editor-foot">
      <span>{{ wordCount }} 字<template v-if="autoSavedTime"> · 本地草稿已自动保存 {{ autoSavedTime }}</template></span>
      <span>支持 Markdown · 图片可粘贴/拖拽 · Ctrl/⌘ + S 保存草稿</span>
    </div>
  </div>
</template>
