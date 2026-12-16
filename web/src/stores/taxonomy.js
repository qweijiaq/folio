import { ref } from 'vue'
import { api } from '../api/client'

// 分类/标签共享缓存（审计中21部分）：模块级 ref + in-flight 去重，模式仿 composables/useDocLinks.js。
// 标签接口按 kind 区分数据源（文章列表取 article 桶，搜索取全量桶），故标签按 kind 分桶缓存；
// `tags` 镜像最近一次加载的桶，视图按自己的 kind 使用返回值或全量桶。
// 分类 CRUD / 文档保存成功后调用 invalidate()，下一次访问自然重取。

export const categories = ref([])
export const tags = ref([])
export const loading = ref(false)

let epoch = 0
let categoriesLoaded = false
let categoriesPending = null
const tagsLoaded = new Set()
const tagsCache = new Map()
const tagsPending = new Map()

// loadCategories 加载并缓存分类列表。
export async function loadCategories(force = false) {
  if (categoriesLoaded && !force) return categories.value
  let pending = categoriesPending
  if (!pending) {
    const generation = epoch
    pending = api
      .get('/categories')
      .then((data) => {
        const items = data.items || []
        categories.value = items
        // 期间被 invalidate 过：数据可能已过期，只回给当前调用方，不进缓存。
        if (generation === epoch) categoriesLoaded = true
        return items
      })
      .catch(() => null)
      .finally(() => {
        if (categoriesPending === pending) categoriesPending = null
      })
    categoriesPending = pending
  }
  return pending
}

// loadTags 加载并缓存标签列表。
export async function loadTags(force = false, kind = '') {
  const bucket = kind || ''
  if (tagsLoaded.has(bucket) && !force) {
    const cached = tagsCache.get(bucket)
    tags.value = cached
    return cached
  }
  let pending = tagsPending.get(bucket)
  if (!pending) {
    const generation = epoch
    pending = api
      .get('/tags', bucket ? { kind: bucket } : undefined)
      .then((data) => {
        const items = data.items || []
        tagsCache.set(bucket, items)
        tags.value = items
        if (generation === epoch) tagsLoaded.add(bucket)
        return items
      })
      .catch(() => null)
      .finally(() => {
        if (tagsPending.get(bucket) === pending) tagsPending.delete(bucket)
      })
    tagsPending.set(bucket, pending)
  }
  return pending
}

// 一次取齐分类与指定 kind 的标签（Articles 这类双取页面用）。
export async function load(force = false, { kind = 'article' } = {}) {
  loading.value = true
  try {
    return await Promise.all([loadCategories(force), loadTags(force, kind)])
  } finally {
    loading.value = false
  }
}

// invalidate 使分类与标签缓存失效。
export function invalidate() {
  epoch += 1
  categoriesLoaded = false
  tagsLoaded.clear()
  tagsCache.clear()
}
