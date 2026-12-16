<script setup>
import { onMounted, ref } from 'vue'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import { confirmDialog } from '../../stores/confirm'
import { categories, invalidate as invalidateTaxonomy, loadCategories as loadTaxonomyCategories } from '../../stores/taxonomy'
import EmptyState from '../../components/EmptyState.vue'
import Icon from '../../components/Icon.vue'

const emit = defineEmits(['loaded'])

const loading = ref(true)
const newCategory = ref({ name: '', sort: 0 })
const editingCategory = ref({ id: 0, name: '', sort: 0 })

// 分类读写走 taxonomy 共享缓存：读命中不发请求；CRUD 成功后失效并重取。
async function loadCategories() {
  const items = await loadTaxonomyCategories()
  if (items === null) toastError(new Error('读取分类失败'))
  loading.value = false
  emit('loaded')
}

// reloadCategories 刷新分类列表。
async function reloadCategories() {
  invalidateTaxonomy()
  await loadCategories()
}

// createCategory 创建分类。
async function createCategory() {
  const name = newCategory.value.name.trim()
  if (!name) {
    toast('请输入分类名称')
    return
  }
  try {
    await api.post('/categories', { name, sort: Number(newCategory.value.sort) || 0 })
    newCategory.value = { name: '', sort: 0 }
    await reloadCategories()
    toast('分类已添加')
  } catch (err) {
    toastError(err)
  }
}

// startEditCategory 进入分类编辑状态。
function startEditCategory(category) {
  editingCategory.value = { id: category.id, name: category.name, sort: category.sort }
}

// cancelEditCategory 取消分类编辑。
function cancelEditCategory() {
  editingCategory.value = { id: 0, name: '', sort: 0 }
}

// saveCategory 保存分类修改。
async function saveCategory() {
  const current = editingCategory.value
  const name = current.name.trim()
  if (!name) {
    toast('分类名称不能为空')
    return
  }
  try {
    await api.put(`/categories/${current.id}`, { name, sort: Number(current.sort) || 0 })
    cancelEditCategory()
    await reloadCategories()
    toast('分类已更新')
  } catch (err) {
    toastError(err)
  }
}

// removeCategory 删除指定分类。
async function removeCategory(category) {
  if (!(await confirmDialog({ title: '删除分类', message: `删除分类「${category.name}」？该分类下的文章会变为未分类。`, confirmText: '删除', danger: true }))) return
  try {
    await api.del(`/categories/${category.id}`)
    await reloadCategories()
    toast('分类已删除')
  } catch (err) {
    toastError(err)
  }
}

onMounted(loadCategories)
</script>

<template>
  <div class="panel">
    <header class="panel-head">
      <h2>分类管理</h2>
      <p>文章可以按分类整理；文档仍然使用左侧目录树。删除分类后，文章会变为未分类。</p>
    </header>

    <form class="category-create" @submit.prevent="createCategory">
      <input v-model="newCategory.name" maxlength="16" placeholder="新分类名称" />
      <input v-model.number="newCategory.sort" class="sort-input" type="number" aria-label="排序" />
      <button class="btn btn-primary btn-sm" type="submit">添加分类</button>
    </form>

    <p v-if="loading" class="muted loading-line">正在加载…</p>
    <EmptyState v-else-if="!categories.length" icon="tag" title="还没有分类" description="先建立一个分类，再在写文章时选择它。" />
    <div v-else class="category-list">
      <div v-for="category in categories" :key="category.id" class="category-row">
        <template v-if="editingCategory.id === category.id">
          <input v-model="editingCategory.name" class="category-edit-input" maxlength="16" />
          <input v-model.number="editingCategory.sort" class="sort-input" type="number" aria-label="排序" />
          <button class="btn btn-primary btn-sm" type="button" @click="saveCategory">保存</button>
          <button class="btn btn-ghost btn-sm" type="button" @click="cancelEditCategory">取消</button>
        </template>
        <template v-else>
          <span class="category-name">{{ category.name }}</span>
          <span class="category-count">{{ category.count }} 篇文章</span>
          <span class="category-sort">排序 {{ category.sort }}</span>
          <div class="category-actions">
            <button class="btn btn-ghost btn-sm" type="button" @click="startEditCategory(category)">编辑</button>
            <button class="icon-btn danger" type="button" aria-label="删除分类" @click="removeCategory(category)">
              <Icon name="trash" :size="16" />
            </button>
          </div>
        </template>
      </div>
    </div>
  </div>
</template>
