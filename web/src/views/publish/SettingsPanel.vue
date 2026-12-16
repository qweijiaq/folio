<script setup>
import { computed, inject } from 'vue'
import ContentFields from '../write/ContentFields.vue'
import SelectBox from '../../components/SelectBox.vue'
import { sameTitle } from './parse'

const model = inject('publishModel')

const statusOptions = [
  { value: 'draft', label: '草稿' },
  { value: 'published', label: '立即发布' }
]
const rootDocs = computed(() => model.allDocs.filter((item) => !item.parentID))
const rootMatch = computed(() => rootDocs.value.find((item) => sameTitle(item.title, model.rootTitle)))
const sectionPool = computed(() => {
  if (rootMatch.value) return model.allDocs.filter((item) => item.parentID === rootMatch.value.id)
  return model.allDocs.filter((item) => item.parentID)
})

// filterDocSuggestions 按关键词过滤父文档候选项。
function filterDocSuggestions(pool, query) {
  const value = String(query || '').trim().toLowerCase()
  const list = value ? pool.filter((item) => item.title.toLowerCase().includes(value)) : pool
  return list.slice(0, 6)
}

const rootSuggestions = computed(() => filterDocSuggestions(rootDocs.value, model.rootTitle))
const sectionSuggestions = computed(() => filterDocSuggestions(sectionPool.value, model.sectionTitle))
const rootHint = computed(() => {
  const value = model.rootTitle.trim()
  if (!value) return '留空会使用默认顶级文档。输入时会提示已有文档。'
  return rootMatch.value
    ? `将复用已有顶级文档「${rootMatch.value.title}」`
    : `将新建顶级文档「${value}」`
})
const sectionHint = computed(() => {
  const value = model.sectionTitle.trim()
  if (!value) return '留空会直接放在顶级文档下。'
  const parent = rootMatch.value
  const existing = parent && model.allDocs.find((item) => item.parentID === parent.id && sameTitle(item.title, value))
  return existing ? `将复用已有文档「${existing.title}」` : `将新建上级文档「${value}」`
})

// pickRoot 将父文档设为根级。
function pickRoot(doc) {
  model.rootTitle = doc.title
  model.rootFocus = false
}

// pickSection 选择指定的父文档。
function pickSection(doc) {
  model.sectionTitle = doc.title
  if (doc.parentID) {
    const parent = model.allDocs.find((item) => item.id === doc.parentID)
    if (parent) model.rootTitle = parent.title
  }
  model.sectionFocus = false
}

// parentTitle 返回当前父文档的标题。
function parentTitle(doc) {
  const parent = model.allDocs.find((item) => item.id === doc.parentID)
  return parent ? `属于 ${parent.title}` : '已有'
}
</script>

<template>
  <section class="publish-panel">
    <h2>批量设置</h2>
    <ContentFields :form="model" :tags-ui="model.tagsUi" :parent-items="model.allDocs" :auto-tree="model.autoTree">
      <label class="checkbox">
        <input v-model="model.autoTree" type="checkbox" />
        自动创建并公开上级目录
      </label>
      <template v-if="model.autoTree">
        <div class="field">
          <label for="publish-root">顶级文档 <span class="hint">输入或选择已有</span></label>
          <div class="suggest-control">
            <input
              id="publish-root"
              v-model="model.rootTitle"
              placeholder="读书笔记"
              autocomplete="off"
              @focus="model.rootFocus = true"
              @blur="model.rootFocus = false"
              @keydown.esc="model.rootFocus = false"
            />
            <div v-if="model.rootFocus && rootSuggestions.length" class="doc-suggest">
              <button
                v-for="doc in rootSuggestions"
                :key="doc.id"
                class="doc-suggest-item"
                type="button"
                @mousedown.prevent="pickRoot(doc)"
              >
                <span>{{ doc.title }}</span>
                <small>{{ doc.status === 'draft' ? '草稿' : '已有' }}</small>
              </button>
            </div>
          </div>
          <p class="hint">{{ rootHint }}</p>
        </div>
        <div class="field">
          <label for="publish-section">上级文档 <span class="hint">输入或选择已有</span></label>
          <div class="suggest-control">
            <input
              id="publish-section"
              v-model="model.sectionTitle"
              :placeholder="model.bookTitle || '认知觉醒'"
              autocomplete="off"
              @focus="model.sectionFocus = true"
              @blur="model.sectionFocus = false"
              @keydown.esc="model.sectionFocus = false"
            />
            <div v-if="model.sectionFocus && sectionSuggestions.length" class="doc-suggest">
              <button
                v-for="doc in sectionSuggestions"
                :key="doc.id"
                class="doc-suggest-item"
                type="button"
                @mousedown.prevent="pickSection(doc)"
              >
                <span>{{ doc.title }}</span>
                <small>{{ doc.status === 'draft' ? '草稿' : parentTitle(doc) }}</small>
              </button>
            </div>
          </div>
          <p class="hint">{{ sectionHint }}</p>
        </div>
        <p class="hint">输入已有标题会自动复用文档；选择其他分区的上级文档时，会自动补全顶级文档。</p>
      </template>
      <label class="checkbox">
        <input v-model="model.searchHidden" type="checkbox" />
        在搜索和文档列表中隐藏（仅作为目录节点）
      </label>
    </ContentFields>

    <div class="field">
      <label>状态</label>
      <SelectBox v-model="model.status" :options="statusOptions" aria-label="状态" />
    </div>
  </section>
</template>
