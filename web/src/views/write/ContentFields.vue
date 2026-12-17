<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import { categories, invalidate as invalidateTaxonomy, tags as allTags, loadTags } from '../../stores/taxonomy'
import { KIND_META, WRITABLE_KINDS } from '../../utils/kinds'
import Icon from '../../components/Icon.vue'
import SelectBox from '../../components/SelectBox.vue'
import { flushTagInput, submitInline } from './shared'

const props = defineProps({
  form: { type: Object, required: true },
  isEdit: { type: Boolean, default: false },
  editingId: { type: Number, default: 0 },
  parentItems: { type: Array, default: () => [] },
  tagsUi: { type: Object, required: true },
  autoTree: Boolean
})
const form = props.form

const categoryCreating = ref(false)
const categoryName = ref('')
const creatingCategory = ref(false)
const categoryOptions = computed(() => [
  { value: null, label: '未分类' },
  ...categories.value.map((category) => ({ value: category.id, label: category.name }))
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
    label: `${'　'.repeat(item.depth || 0)}${item.title}${item.status === 'draft' ? '（草稿）' : ''}${item.private ? '（私密）' : ''}`
  }))
])
// createCategoryInline 在写作页快速创建分类。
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

// addTag 将输入标签加入当前文档。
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

// pickSuggestion 选择标签建议。
function pickSuggestion(item) {
  if (form.tags.length >= 6) return
  if (!form.tags.some((t) => t.toLowerCase() === String(item.name).toLowerCase())) {
    form.tags = [...form.tags, item.name]
  }
  props.tagsUi.input = ''
  tagSuggestOpen.value = false
  tagActiveIndex.value = -1
}

// onTagInput 处理标签输入并更新建议。
function onTagInput() {
  tagSuggestOpen.value = true
  tagActiveIndex.value = -1
}

// onTagKeyNav 在标签建议中移动高亮项。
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

// onTagKey 处理标签输入框的回车与删除按键。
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

// onTagPaste 处理粘贴的多标签文本。
function onTagPaste(event) {
  const text = event.clipboardData?.getData('text') || ''
  if (!/[、,，;；\n]/.test(text)) return
  event.preventDefault()
  props.tagsUi.input = `${props.tagsUi.input}${text}`
  addTag()
}

// removeTag 从当前文档移除标签。
function removeTag(tag) {
  form.tags = form.tags.filter((item) => item !== tag)
}
defineExpose({ get busy() { return categoryCreating.value || creatingCategory.value } })
</script>

<template>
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
          :disabled="isEdit"
          @click="form.kind = kind"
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

    <slot v-if="form.kind === 'doc'" />
    <div v-if="form.kind === 'doc' && !autoTree" class="field">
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
</template>
