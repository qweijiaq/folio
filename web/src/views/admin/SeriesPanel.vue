<script setup>
import { onMounted, reactive, ref } from 'vue'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import { confirmDialog } from '../../stores/confirm'
import { timeAgo, dateTimeShort } from '../../utils/format'
import { useGuardedAsync } from '../../composables/useRequest'
import EmptyState from '../../components/EmptyState.vue'

const emit = defineEmits(['loaded'])

const { run: guardedRun } = useGuardedAsync()

const loading = ref(true)
const seriesList = ref([])
const seriesForm = reactive({ title: '', description: '', tagsText: '' })
const editingSeries = ref(0)
const savingSeries = ref(false)

// loadSeriesAdmin 加载后台系列列表。
async function loadSeriesAdmin() {
  const { stale, value, error } = await guardedRun(({ signal }) => api.get('/me/series', undefined, { signal }))
  if (stale) return
  if (error) toastError(error)
  else seriesList.value = value.items || []
  loading.value = false
  emit('loaded')
}

// resetSeriesForm 重置系列表单。
function resetSeriesForm() {
  editingSeries.value = 0
  seriesForm.title = ''
  seriesForm.description = ''
  seriesForm.tagsText = ''
}

// editSeries 将系列信息填入编辑表单。
function editSeries(item) {
  editingSeries.value = item.id
  seriesForm.title = item.title || ''
  seriesForm.description = item.description || ''
  seriesForm.tagsText = (item.tags || []).join('、')
}

// saveSeries 创建或更新系列。
async function saveSeries() {
  const title = seriesForm.title.trim()
  if (!title) {
    toast('合集名称不能为空')
    return
  }
  savingSeries.value = true
  try {
    const tags = seriesForm.tagsText.split(/[、,，;；\s]+/).map((t) => t.trim().replace(/^#+/, '')).filter(Boolean).slice(0, 6)
    if (editingSeries.value) {
      await api.put(`/series/${editingSeries.value}`, { title, description: seriesForm.description.trim(), tags })
      toast('合集已更新')
    } else {
      await api.post('/series', { title, description: seriesForm.description.trim(), tags })
      toast('合集已创建')
    }
    resetSeriesForm()
    await loadSeriesAdmin()
  } catch (err) {
    toastError(err)
  } finally {
    savingSeries.value = false
  }
}

// removeSeries 删除指定系列。
async function removeSeries(item) {
  if (!(await confirmDialog({ title: '删除合集', message: `删除合集「${item.title}」？里面的文章会保留，只是不再属于这个合集。`, confirmText: '删除', danger: true }))) return
  try {
    await api.del(`/series/${item.id}`)
    if (editingSeries.value === item.id) resetSeriesForm()
    await loadSeriesAdmin()
    toast('合集已删除')
  } catch (err) {
    toastError(err)
  }
}

onMounted(loadSeriesAdmin)
</script>

<template>
  <div class="panel">
    <header class="panel-head">
      <h2>合集管理</h2>
      <p>把同一主题的文章整理成合集。合集会出现在公开的「合集」页，文章可以单独设置合集内排序。</p>
    </header>

    <form class="settings-form series-form" @submit.prevent="saveSeries">
      <div class="form-row">
        <div class="field">
          <label for="series-title">合集名称</label>
          <input id="series-title" v-model="seriesForm.title" maxlength="120" placeholder="例如：把博客和文档放在一起" />
        </div>
        <div class="form-actions">
          <button v-if="editingSeries" class="btn btn-ghost btn-sm" type="button" @click="resetSeriesForm">取消编辑</button>
          <button class="btn btn-primary btn-sm" type="submit" :disabled="savingSeries">
            {{ savingSeries ? '保存中…' : editingSeries ? '保存修改' : '新建合集' }}
          </button>
        </div>
      </div>
      <div class="field">
        <label for="series-desc">合集介绍 <span class="hint">可选</span></label>
        <textarea id="series-desc" v-model="seriesForm.description" rows="2" maxlength="500" placeholder="这批文章大概在讲什么？"></textarea>
      </div>
      <div class="field">
        <label for="series-tags">标签 <span class="hint">用、或逗号分隔，最多 6 个</span></label>
        <input id="series-tags" v-model="seriesForm.tagsText" placeholder="例如：设计、前端、连载" />
      </div>
    </form>

    <p v-if="loading" class="muted loading-line">正在加载合集…</p>
    <EmptyState
      v-else-if="!seriesList.length"
      icon="layers"
      title="还没有合集"
      description="先创建一个合集，然后在编辑器里把文章归入它。"
    />
    <div v-else class="series-admin-list">
      <article v-for="item in seriesList" :key="item.id" class="series-admin-row">
        <div class="series-admin-main">
          <strong>{{ item.title }}</strong>
          <p>{{ item.description || '暂无介绍' }}</p>
          <span>{{ item.count }} 篇文章 · 更新于 <time :datetime="item.updatedAt" :title="dateTimeShort(item.updatedAt)">{{ timeAgo(item.updatedAt) }}</time></span>
        </div>
        <div class="series-admin-actions">
          <RouterLink :to="`/series/${item.id}`" class="text-link">查看</RouterLink>
          <button class="text-link" type="button" @click="editSeries(item)">编辑</button>
          <button class="text-link danger" type="button" @click="removeSeries(item)">删除</button>
        </div>
      </article>
    </div>
  </div>
</template>
