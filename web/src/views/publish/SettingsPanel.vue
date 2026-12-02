<script setup>
// 发布设置面板：类型/标题/摘要/标签/分类/上级文档（含自动建树与建议）/状态/参考文风/AI 视角。
// 契约：与壳层共享 provide('publishModel') 的 reactive 模型；allDocs 由壳层
// onMounted 拉取（保持原请求时机），参考文档读取的 watch 也在壳层（review 依赖）。
import { computed, inject } from 'vue'
import { categories } from '../../stores/taxonomy'
import SelectBox from '../../components/SelectBox.vue'
import { sameTitle } from './parse'

const model = inject('publishModel')

const perspectiveOptions = [
  { value: 'god', label: '上帝视角（不用我/你）' },
  { value: 'first', label: '第一人称（我）' },
  { value: 'third', label: '第三人称（他/她）' }
]
const statusOptions = [
  { value: 'draft', label: '草稿（推荐先审后发）' },
  { value: 'published', label: '立即发布' }
]
const categoryOptions = computed(() => [
  { value: null, label: '未分类' },
  ...categories.value.map((item) => ({ value: item.id, label: item.name }))
])

function docDepth(doc) {
  const byId = new Map(model.allDocs.map((item) => [item.id, item]))
  let value = 0
  let current = doc
  const seen = new Set()
  while (current?.parentID && value < 20 && !seen.has(current.id)) {
    seen.add(current.id)
    current = byId.get(current.parentID)
    value += 1
  }
  return value
}
const parentOptions = computed(() => [
  { value: null, label: '无（顶级文档）' },
  ...model.allDocs.map((item) => ({
    value: item.id,
    label: `${'　'.repeat(docDepth(item))}${item.title}${item.status === 'draft' ? '（草稿）' : ''}`
  }))
])
const referenceOptions = computed(() => [
  { value: null, label: '不参考' },
  ...model.allDocs.map((item) => ({
    value: item.id,
    label: `${'　'.repeat(docDepth(item))}${item.title}`
  }))
])

const rootDocs = computed(() => model.allDocs.filter((item) => !item.parentID))
const rootMatch = computed(() => rootDocs.value.find((item) => sameTitle(item.title, model.rootTitle)))
const sectionPool = computed(() => {
  if (rootMatch.value) return model.allDocs.filter((item) => item.parentID === rootMatch.value.id)
  return model.allDocs.filter((item) => item.parentID)
})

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

function pickRoot(doc) {
  model.rootTitle = doc.title
  model.rootFocus = false
}

function pickSection(doc) {
  model.sectionTitle = doc.title
  if (doc.parentID) {
    const parent = model.allDocs.find((item) => item.id === doc.parentID)
    if (parent) model.rootTitle = parent.title
  }
  model.sectionFocus = false
}

function parentTitle(doc) {
  const parent = model.allDocs.find((item) => item.id === doc.parentID)
  return parent ? `属于 ${parent.title}` : '已有'
}
</script>

<template>
  <section class="publish-panel">
    <h2>2. 发布设置</h2>
    <div class="field">
      <label>类型</label>
      <div class="segmented">
        <button type="button" :class="{ active: model.targetKind === 'doc' }" @click="model.targetKind = 'doc'">文档</button>
        <button type="button" :class="{ active: model.targetKind === 'article' }" @click="model.targetKind = 'article'">文章</button>
      </div>
    </div>
    <div class="field">
      <label for="publish-title">标题</label>
      <input id="publish-title" v-model="model.title" maxlength="120" placeholder="标题" />
    </div>
    <div class="field">
      <label for="publish-abstract">摘要 <span class="hint">留空自动截取</span></label>
      <textarea id="publish-abstract" v-model="model.abstract" rows="3" maxlength="500" placeholder="一句话说明它讲了什么…"></textarea>
    </div>
    <div class="field">
      <label for="publish-tags">标签 <span class="hint">用、或逗号分隔</span></label>
      <input id="publish-tags" v-model="model.tagsText" placeholder="读书笔记、认知觉醒、成长" />
    </div>

    <div v-if="model.targetKind === 'article'" class="field">
      <label>分类</label>
      <SelectBox v-model="model.categoryID" :options="categoryOptions" placeholder="未分类" />
    </div>

    <template v-else>
      <label class="checkbox">
        <input v-model="model.autoTree" type="checkbox" />
        自动创建上级文档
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
      <div v-else class="field">
        <label>上级文档</label>
        <SelectBox v-model="model.parentID" :options="parentOptions" placeholder="无（顶级文档）" />
      </div>
      <label class="checkbox">
        <input v-model="model.searchHidden" type="checkbox" />
        在搜索和文档列表中隐藏（仅作为目录节点）
      </label>
    </template>

    <div class="field">
      <label>状态</label>
      <SelectBox v-model="model.status" :options="statusOptions" />
    </div>
    <div class="field">
      <label>参考文风 <span class="hint">可选</span></label>
      <SelectBox v-model="model.referenceID" :options="referenceOptions" placeholder="不参考" />
      <p class="hint">
        {{ model.referenceLoading ? '正在读取参考文档…' : model.referenceTitle ? `参考：${model.referenceTitle}` : '选一篇已发布文档，AI 会学习它的句长、节奏和用词。' }}
      </p>
    </div>
    <div class="field">
      <label>AI 视角</label>
      <SelectBox v-model="model.perspective" :options="perspectiveOptions" />
    </div>
    <label class="checkbox">
      <input v-model="model.removeAIFlavor" type="checkbox" />
      去 AI 味
    </label>
    <p class="hint">审校会检查错别字、标点、标题层级、图注编号，并给出可应用的修改。</p>
  </section>
</template>
