<script setup>
// 编辑器左侧设置栏：标题/摘要/类型/分类/合集/标签/附件/定时发布/文档归属等。
// 契约：form 是壳层的 reactive 表单引用，字段就地双向绑定；tagsUi 也是壳层
// reactive（保存时要 flush 输入框残留，故不能只放本组件内）；parentItems/
// seriesOptions 由壳层 load() 拉取（保持原请求时机），只读；新建合集通过
// series-created 事件交回壳层写入列表。collapsed/toggle 由壳层持有，因为
// editor-shell 的外层类名联动在壳层模板上。
import { computed, onMounted, ref } from 'vue'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import { categories, invalidate as invalidateTaxonomy, tags as allTags, loadTags } from '../../stores/taxonomy'
import { dateTimeShort } from '../../utils/format'
import { KIND_META, WRITABLE_KINDS } from '../../utils/kinds'
import Icon from '../../components/Icon.vue'
import SelectBox from '../../components/SelectBox.vue'
import AttachmentPanel from './AttachmentPanel.vue'
import SchedulePicker from '../../components/SchedulePicker.vue'
import { flushTagInput } from './shared'

const props = defineProps({
  form: { type: Object, required: true },
  isEdit: { type: Boolean, default: false },
  editingId: { type: Number, default: 0 },
  parentItems: { type: Array, default: () => [] },
  seriesOptions: { type: Array, default: () => [] },
  tagsUi: { type: Object, required: true },
  collapsed: { type: Boolean, default: false }
})
const emit = defineEmits(['toggle', 'series-created'])

const form = props.form

const categoryCreating = ref(false)
const categoryName = ref('')
const creatingCategory = ref(false)
const seriesCreating = ref(false)
const seriesTitle = ref('')
const creatingSeries = ref(false)

const categoryOptions = computed(() => [
  { value: null, label: '未分类' },
  ...categories.value.map((category) => ({ value: category.id, label: category.name }))
])
const seriesSelectOptions = computed(() => [
  { value: null, label: '不属于合集' },
  ...props.seriesOptions.map((series) => ({ value: series.id, label: `${series.title}（${series.count}）` }))
])
const parentOptions = computed(() => {
  if (form.kind !== 'doc') return []
  const blocked = new Set()
  if (props.isEdit) {
    blocked.add(props.editingId)
    let changed = true
    while (changed) {
      changed = false
      props.parentItems.forEach((item) => {
        if (item.parentID && blocked.has(item.parentID) && !blocked.has(item.id)) {
          blocked.add(item.id)
          changed = true
        }
      })
    }
  }
  return props.parentItems.filter((item) => !blocked.has(item.id))
})
const parentSelectOptions = computed(() => [
  { value: null, label: '无（顶级文档）' },
  ...parentOptions.value.map((item) => ({
    value: item.id,
    label: `${'　'.repeat(item.depth)}${item.title}${item.private ? '（私密）' : ''}`
  }))
])
const parentPrivate = computed(() => {
  if (form.kind !== 'doc' || !form.parentID) return false
  const byId = new Map(props.parentItems.map((item) => [Number(item.id), item]))
  let current = byId.get(Number(form.parentID))
  for (let i = 0; i < 20 && current; i += 1) {
    if (current.private) return true
    current = current.parentID ? byId.get(Number(current.parentID)) : null
  }
  return false
})
const advancedSummary = computed(() => {
  const tags = []
  if (form.seriesID) tags.push('合集')
  if (form.attachments?.length) tags.push(`${form.attachments.length} 附件`)
  if (form.publishAt) tags.push('定时')
  if (form.pinned) tags.push('置顶')
  if (form.private) tags.push('私密')
  if (form.searchHidden) tags.push('隐藏')
  if (form.liveDoc) tags.push('活文档')
  if (form.openComment === false) tags.push('关评论')
  return tags
})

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
    emit('series-created', { ...data.series, count: 0 })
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

function submitInline(event, submit) {
  if (event.isComposing || event.keyCode === 229) return
  event.preventDefault()
  submit()
}

function addTag() {
  flushTagInput(form, props.tagsUi)
  tagSuggestOpen.value = false
}

// ── 标签自动补全 ─────────────────────────────────────────────
// 站内已有标签只用在标签云，写文章时得凭记忆重敲。这里按输入前缀在已有标签里过滤，
// 键盘上下选择 + 回车确认；候选项排除已选中的标签。
const tagSuggestOpen = ref(false)
const tagActiveIndex = ref(-1)
const tagSuggestions = computed(() => {
  const q = String(props.tagsUi.input || '').trim().toLowerCase()
  if (!q) return []
  const chosen = new Set(form.tags.map((t) => t.toLowerCase()))
  return allTags.value
    .filter((item) => !chosen.has(String(item.name).toLowerCase()))
    .filter((item) => String(item.name).toLowerCase().includes(q))
    .slice(0, 8)
})

function pickSuggestion(item) {
  if (form.tags.length >= 6) return
  if (!form.tags.some((t) => t.toLowerCase() === String(item.name).toLowerCase())) {
    form.tags = [...form.tags, item.name]
  }
  props.tagsUi.input = ''
  tagSuggestOpen.value = false
  tagActiveIndex.value = -1
}

function onTagInput() {
  tagSuggestOpen.value = true
  tagActiveIndex.value = -1
}

function onTagKeyNav(event) {
  if (!tagSuggestOpen.value || !tagSuggestions.value.length) return false
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    tagActiveIndex.value = (tagActiveIndex.value + 1) % tagSuggestions.value.length
    return true
  }
  if (event.key === 'ArrowUp') {
    event.preventDefault()
    tagActiveIndex.value = tagActiveIndex.value <= 0 ? tagSuggestions.value.length - 1 : tagActiveIndex.value - 1
    return true
  }
  if (event.key === 'Enter' && tagActiveIndex.value >= 0) {
    event.preventDefault()
    pickSuggestion(tagSuggestions.value[tagActiveIndex.value])
    return true
  }
  if (event.key === 'Escape') {
    tagSuggestOpen.value = false
    tagActiveIndex.value = -1
    return true
  }
  return false
}

onMounted(() => {
  // 写文章需要全站标签做补全（不只是当前 kind 的桶）。
  loadTags(false)
})

function onTagKey(event) {
  if (event.isComposing || event.keyCode === 229) return
  if (onTagKeyNav(event)) return
  if (event.key === 'Enter' || event.key === ',' || event.key === '，' || event.key === '、' || event.key === ';' || event.key === '；') {
    event.preventDefault()
    addTag()
  }
  if (event.key === 'Backspace' && !props.tagsUi.input && form.tags.length) {
    form.tags.pop()
  }
}

function onTagPaste(event) {
  const text = event.clipboardData?.getData('text') || ''
  if (!/[、,，;；\n]/.test(text)) return
  event.preventDefault()
  props.tagsUi.input = `${props.tagsUi.input}${text}`
  addTag()
}

function removeTag(tag) {
  form.tags = form.tags.filter((item) => item !== tag)
}
</script>

<template>
  <aside class="editor-fields" :class="{ collapsed }">
    <button class="editor-fields-toggle" type="button" @click="emit('toggle')" :aria-expanded="!collapsed">
      <Icon :name="collapsed ? 'chevronRight' : 'chevronLeft'" :size="15" />
      <span>{{ collapsed ? '展开设置' : '收起设置' }}</span>
    </button>
    <template v-if="!collapsed">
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
      <div class="segmented segmented--wrap" :class="{ disabled: isEdit }">
        <button
          v-for="kind in WRITABLE_KINDS"
          :key="kind"
          type="button"
          :class="{ active: form.kind === kind }"
          @click="!isEdit && (form.kind = kind)"
        >
          {{ KIND_META[kind].label }}
        </button>
      </div>
      <p class="hint">{{ KIND_META[form.kind]?.hint || KIND_META.article.hint }}</p>
      <p v-if="isEdit" class="hint">内容的发布后类型不可更改，需要换类型请新建一篇。</p>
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
        <input v-model="categoryName" maxlength="16" placeholder="新分类名称" @keydown.enter="submitInline($event, createCategoryInline)" />
        <button class="btn btn-ghost btn-sm" type="button" :disabled="creatingCategory" @click="createCategoryInline">
          {{ creatingCategory ? '创建中…' : '添加' }}
        </button>
      </div>
    </div>

    <div v-if="form.kind === 'doc'" class="field">
      <label for="editor-parent">上级文档</label>
      <SelectBox id="editor-parent" v-model="form.parentID" :options="parentSelectOptions" placeholder="无（顶级文档）" />
    </div>

    <div class="field">
      <label for="editor-tags">标签 <span class="hint">最多 6 个</span></label>
      <div class="tag-editor" @focusout="tagSuggestOpen = false">
        <span v-for="tag in form.tags" :key="tag" class="tag">
          {{ tag }}
          <button type="button" aria-label="移除标签" @click="removeTag(tag)">
            <Icon name="close" :size="12" />
          </button>
        </span>
        <input
          id="editor-tags"
          v-model="tagsUi.input"
          maxlength="200"
          placeholder="回车或逗号添加，可一次粘贴多个"
          role="combobox"
          :aria-expanded="tagSuggestOpen && tagSuggestions.length > 0"
          aria-autocomplete="list"
          aria-controls="tag-suggest-list"
          :aria-activedescendant="tagSuggestOpen && tagActiveIndex >= 0 ? 'tag-option-' + tagActiveIndex : undefined"
          @keydown="onTagKey"
          @input="onTagInput"
          @focus="onTagInput"
          @paste="onTagPaste"
          @blur="addTag"
        />
        <ul
          v-if="tagSuggestOpen && tagSuggestions.length"
          id="tag-suggest-list"
          class="tag-suggest"
          role="listbox"
        >
          <li
            v-for="(item, index) in tagSuggestions"
            :key="item.name"
            :id="'tag-option-' + index"
            role="option"
            :aria-selected="index === tagActiveIndex"
            :class="{ 'is-active': index === tagActiveIndex }"
            @mousedown.prevent="pickSuggestion(item)"
          >
            {{ item.name }}
            <span class="tag-suggest-count">{{ item.count }}</span>
          </li>
        </ul>
      </div>
    </div>

    <details class="disclosure-panel" :open="advancedSummary.length > 0">
      <summary class="disclosure-summary">
        <span>更多发布与高级设置</span>
        <span v-if="advancedSummary.length" class="disclosure-badge">{{ advancedSummary.slice(0, 2).join(' · ') }}{{ advancedSummary.length > 2 ? ` +${advancedSummary.length - 2}` : '' }}</span>
        <Icon name="chevronDown" :size="14" class="disclosure-arrow" />
      </summary>
      <div class="disclosure-body">
        <div v-if="form.kind === 'article'" class="form-row form-row--aside series-fields">
          <div class="field">
            <div class="field-label-row">
              <label for="editor-series">所属合集 <span class="hint">可选</span></label>
              <button class="text-link" type="button" @click="seriesCreating = !seriesCreating">
                {{ seriesCreating ? '收起' : '+ 新建' }}
              </button>
            </div>
            <SelectBox id="editor-series" v-model="form.seriesID" :options="seriesSelectOptions" placeholder="不属于合集" />
            <div v-if="seriesCreating" class="inline-create">
              <input v-model="seriesTitle" maxlength="120" placeholder="新合集名称" @keydown.enter="submitInline($event, createSeriesInline)" />
              <button class="btn btn-ghost btn-sm" type="button" :disabled="creatingSeries" @click="createSeriesInline">
                {{ creatingSeries ? '创建中…' : '添加' }}
              </button>
            </div>
          </div>
          <div class="field field--narrow">
            <label for="editor-series-order">合集排序</label>
            <input id="editor-series-order" v-model.number="form.seriesOrder" class="input-short" type="number" min="0" :disabled="!form.seriesID" />
          </div>
        </div>

        <AttachmentPanel :form="form" />

        <div class="field">
          <label for="editor-publish-at">定时发布 <span class="hint">可选</span></label>
          <SchedulePicker id="editor-publish-at" v-model="form.publishAt" />
          <p v-if="form.publishAt && form.status !== 'published'" class="hint">
            点击「{{ form.status === 'scheduled' ? '更新定时' : '定时发布' }}」后，内容会在 {{ dateTimeShort(form.publishAt) }} 自动公开。
          </p>
          <p v-else class="hint">留空则点击发布时立即公开。</p>
        </div>

        <template v-if="form.kind === 'doc'">
          <div class="form-row form-row--compact">
            <div class="field field--narrow">
              <label for="editor-sort">同级排序</label>
              <input id="editor-sort" v-model.number="form.sort" class="input-short" type="number" min="0" />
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
          <label class="checkbox">
            <input v-model="form.liveDoc" type="checkbox" />
            活文档（允许读者向 AI 提问本文）
          </label>
          <p class="hint">打开后，读者在正文里选中一段文字，就能就这篇文档追问 AI；范围限定本文。</p>
        </template>
        <template v-else-if="form.kind === 'article'">
          <label class="checkbox">
            <input v-model="form.pinned" type="checkbox" />
            在列表中置顶
          </label>
        </template>
        <div v-else class="field">
          <label for="editor-resource-sort">列表排序 <span class="hint">数字越大越靠前</span></label>
          <input id="editor-resource-sort" v-model.number="form.sort" class="input-short" type="number" min="0" />
          <p class="hint">{{ KIND_META[form.kind]?.label || '内容' }}页按这个数字倒序排列，同分时看发布时间。</p>
        </div>

        <label class="checkbox">
          <input v-model="form.openComment" type="checkbox" />
          允许读者评论
        </label>
      </div>
    </details>

    <div class="editor-note">
      <Icon name="info" :size="15" />
      <span>封面与头像由代码生成，不支持上传。正文图片可以直接粘贴、拖拽，或点工具栏的「图片」上传。</span>
    </div>
    </template>
  </aside>
</template>
