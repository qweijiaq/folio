<script setup>
import { onMounted, reactive, ref } from 'vue'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import { confirmDialog } from '../../stores/confirm'
import { useGuardedAsync } from '../../composables/useRequest'
import EmptyState from '../../components/EmptyState.vue'
import SelectBox from '../../components/SelectBox.vue'
import Icon from '../../components/Icon.vue'

// 外链作品管理：人生轨迹 / 影音观止 两频道的卡片。
// 卡片只指向站外（七牛托管的图解长文 / 精读报告），不经这里上传文件；
// illustrated-book 通过 /api/admin/works-publish 幂等推送，也会出现在同一张表里。
const emit = defineEmits(['loaded'])

const { run: guardedRun } = useGuardedAsync()

const channelOptions = [
  { value: 'trajectory', label: '人生轨迹' },
  { value: 'watch', label: '影音观止' }
]
const channelLabel = (value) => channelOptions.find((o) => o.value === value)?.label || value

const loading = ref(true)
const works = ref([])
const filterChannel = ref('')
const savingWork = ref(false)
const editingId = ref(0)

const form = reactive({
  channel: 'trajectory',
  title: '',
  summary: '',
  sourceURL: '',
  coverURL: '',
  origin: '',
  sort: 0,
  visible: true,
  tagsText: ''
})

function resetForm() {
  editingId.value = 0
  Object.assign(form, {
    channel: filterChannel.value || 'trajectory',
    title: '',
    summary: '',
    sourceURL: '',
    coverURL: '',
    origin: '',
    sort: 0,
    visible: true,
    tagsText: ''
  })
}

async function loadWorks() {
  const { stale, value, error } = await guardedRun(({ signal }) =>
    api.get('/admin/works', filterChannel.value ? { channel: filterChannel.value } : undefined, { signal })
  )
  if (stale) return
  if (error) toastError(error)
  else works.value = value.items || []
  loading.value = false
  emit('loaded')
}

function setFilter(value) {
  filterChannel.value = value
  loadWorks()
}

function startEdit(work) {
  editingId.value = work.id
  Object.assign(form, {
    channel: work.channel,
    title: work.title,
    summary: work.summary || '',
    sourceURL: work.sourceURL,
    coverURL: work.coverURL || '',
    origin: work.origin || '',
    sort: work.sort || 0,
    visible: work.visible !== false,
    tagsText: (work.tags || []).join('、')
  })
}

async function save() {
  const title = form.title.trim()
  const sourceURL = form.sourceURL.trim()
  if (!title) return toast('请填写标题')
  if (!/^https?:\/\//i.test(sourceURL)) return toast('外链需以 http:// 或 https:// 开头')
  savingWork.value = true
  const payload = {
    channel: form.channel,
    title,
    summary: form.summary.trim(),
    sourceURL,
    coverURL: form.coverURL.trim(),
    origin: form.origin.trim(),
    sort: Number(form.sort) || 0,
    visible: form.visible,
    // 标签用顿号/逗号分隔，与项目面板同口径。
    tags: form.tagsText.split(/[、,，;；\s]+/).map((t) => t.trim().replace(/^#+/, '')).filter(Boolean).slice(0, 6)
  }
  try {
    if (editingId.value) await api.put(`/admin/works/${editingId.value}`, payload)
    else await api.post('/admin/works', payload)
    toast(editingId.value ? '已保存' : '已新增')
    resetForm()
    await loadWorks()
  } catch (err) {
    toastError(err)
  } finally {
    savingWork.value = false
  }
}

async function removeWork(work) {
  if (!(await confirmDialog({ title: '删除作品', message: `删除「${work.title}」？只删卡片，不动七牛上的长文。`, confirmText: '删除', danger: true }))) return
  try {
    await api.del(`/admin/works/${work.id}`)
    toast('已删除')
    if (editingId.value === work.id) resetForm()
    await loadWorks()
  } catch (err) {
    toastError(err)
  }
}

onMounted(loadWorks)
</script>

<template>
  <div class="panel">
    <header class="panel-head panel-head--row">
      <div>
        <h2>外链作品</h2>
        <p>人生轨迹 / 影音观止 的卡片，点开跳到七牛托管的图解长文或精读报告。illustrated-book 会推送到同一张表，可在这里统一改标题与排序。</p>
      </div>
      <div class="folder-chips">
        <button type="button" class="tag" :class="{ 'tag--active': !filterChannel }" @click="setFilter('')">全部</button>
        <button
          v-for="opt in channelOptions"
          :key="opt.value"
          type="button"
          class="tag"
          :class="{ 'tag--active': filterChannel === opt.value }"
          @click="setFilter(opt.value)"
        >
          {{ opt.label }}
        </button>
      </div>
    </header>

    <form class="settings-form" @submit.prevent="save">
      <h3>{{ editingId ? '编辑作品' : '新增作品' }}</h3>
      <div class="form-row">
        <div class="field">
          <label for="work-channel">频道</label>
          <SelectBox id="work-channel" v-model="form.channel" :options="channelOptions" />
        </div>
        <div class="field">
          <label for="work-origin">来源标注 <span class="hint">可选</span></label>
          <input id="work-origin" v-model="form.origin" maxlength="200" placeholder="例如：B站 · 某访谈" />
        </div>
      </div>
      <div class="field">
        <label for="work-title">标题</label>
        <input id="work-title" v-model="form.title" maxlength="200" />
      </div>
      <div class="field">
        <label for="work-summary">一句话摘要 <span class="hint">卡片上最多显示三行</span></label>
        <textarea id="work-summary" v-model="form.summary" rows="2" maxlength="500"></textarea>
      </div>
      <div class="field">
        <label for="work-url">外链地址（七牛的 index.html）</label>
        <input id="work-url" v-model="form.sourceURL" maxlength="1000" placeholder="https://cdn.example.com/trajectory/1/index.html" />
      </div>
      <div class="field">
        <label for="work-cover">封面地址 <span class="hint">可选，留空用占位卡</span></label>
        <input id="work-cover" v-model="form.coverURL" maxlength="1000" placeholder="https://cdn.example.com/trajectory/1/og.png" />
      </div>
      <div class="field">
        <label for="work-tags">标签 <span class="hint">用、或逗号分隔，最多 6 个</span></label>
        <input id="work-tags" v-model="form.tagsText" placeholder="例如：影音、访谈、成长" />
      </div>
      <div class="form-row">
        <div class="field">
          <label for="work-sort">排序 <span class="hint">小在前</span></label>
          <input id="work-sort" v-model.number="form.sort" type="number" min="0" />
        </div>
        <label class="switch-row">
          <input v-model="form.visible" type="checkbox" />
          <span><strong>公开显示</strong><small>取消后仅后台可见</small></span>
        </label>
      </div>
      <div class="form-actions">
        <button v-if="editingId" type="button" class="btn btn-ghost btn-sm" @click="resetForm">取消编辑</button>
        <button class="btn btn-primary btn-sm" type="submit" :disabled="savingWork">
          {{ savingWork ? '保存中…' : editingId ? '保存' : '新增' }}
        </button>
      </div>
    </form>

    <p v-if="loading" class="muted loading-line">正在加载…</p>
    <EmptyState v-else-if="!works.length" icon="layers" title="还没有作品" description="在上面新增，或在 illustrated-book 里推送一篇。" />
    <div v-else class="admin-table">
      <div class="admin-table-head">
        <span>标题</span><span>频道</span><span>外链</span><span>状态</span><span>操作</span>
      </div>
      <div v-for="work in works" :key="work.id" class="admin-table-row">
        <span data-label="标题">{{ work.title }}</span>
        <span data-label="频道"><span class="badge">{{ channelLabel(work.channel) }}</span></span>
        <span data-label="外链" class="log-detail">
          <a :href="work.sourceURL" target="_blank" rel="noopener" class="text-link">打开</a>
        </span>
        <span data-label="状态">{{ work.visible ? '公开' : '隐藏' }}</span>
        <span data-label="操作">
          <button class="text-link" type="button" @click="startEdit(work)">编辑</button>
          <button class="text-link danger" type="button" @click="removeWork(work)">
            <Icon name="trash" :size="14" />
          </button>
        </span>
      </div>
    </div>
  </div>
</template>
