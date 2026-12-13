<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import { confirmDialog } from '../../stores/confirm'
import { formatBytes, timeAgo, dateTimeShort } from '../../utils/format'
import { auth } from '../../stores/auth'
import { ASSET_TYPE_ORDER, MEDIA_TYPES, mediaTypeConfig } from '../../utils/media'
import { useGuardedAsync } from '../../composables/useRequest'
import EmptyState from '../../components/EmptyState.vue'
import Icon from '../../components/Icon.vue'
import Pagination from '../../components/Pagination.vue'
import SelectBox from '../../components/SelectBox.vue'
import { LIST_PAGE_SIZE, reloadAfterRemove } from './shared'

// MediaPanel 是 /media 资源库的写入端：上传、编辑元数据、删除。
// 后端接口：POST /api/media（multipart，assetType 必填）、PUT /api/media/:id、DELETE /api/media/:id。
// 列表走 GET /api/media?status=all，连隐藏项一起看——否则隐藏后就没法在后台找回来。
const emit = defineEmits(['loaded'])

const { run: guardedRun } = useGuardedAsync()

// 能力判断：能改别人资源的只有超管（后端 MediaUpdate/Delete 同口径）。
// 非超管看到的别人资源不渲染编辑/隐藏/删除按钮，而不是点了才吃 403。
const isSuper = computed(() => auth.user?.role === 'super_admin')
function canManage(item) {
  return isSuper.value || item.authorID === auth.user?.id
}

const loading = ref(true)
const items = ref([])
const total = ref(0)
const page = ref(1)
const typeFilter = ref('')

const uploading = ref(false)
const fileInput = ref(null)
const pickedFile = ref(null)
const uploadForm = reactive({ assetType: 'image', title: '', tags: '', description: '' })

// 编辑：一次只展开一行，避免每行都挂一套表单。
const editingId = ref(0)
const savingEdit = ref(false)
const editForm = reactive({ title: '', sort: 0 })

const typeOptions = computed(() =>
  ASSET_TYPE_ORDER.map((type) => ({ value: type, label: MEDIA_TYPES[type].label }))
)

const uploadAccept = computed(() => {
  switch (uploadForm.assetType) {
    case 'video': return 'video/mp4,video/webm'
    case 'audio': return 'audio/mpeg,audio/mp4,audio/ogg'
    case 'slides': return 'application/pdf'
    case 'iconpack': return 'application/zip,image/svg+xml,image/png,image/jpeg'
    default: return 'image/png,image/jpeg,image/gif,image/webp,image/svg+xml'
  }
})

async function load(target = page.value) {
  page.value = target
  const { stale, value, error } = await guardedRun(({ signal }) =>
    api.get(
      '/media',
      {
        page: target,
        pageSize: LIST_PAGE_SIZE,
        type: typeFilter.value || undefined,
        status: 'all'
      },
      { signal }
    )
  )
  if (stale) return
  if (error) toastError(error)
  else {
    items.value = value.items || []
    total.value = value.total || 0
  }
  loading.value = false
  emit('loaded')
}

function applyTypeFilter(type) {
  typeFilter.value = type
  load(1)
}

function onPickFile(event) {
  pickedFile.value = event.target.files?.[0] || null
  event.target.value = ''
}

async function submitUpload() {
  if (!pickedFile.value) {
    toast('请先选择文件')
    return
  }
  uploading.value = true
  try {
    const data = await api.uploadMedia(pickedFile.value, {
      assetType: uploadForm.assetType,
      title: uploadForm.title.trim(),
      tags: uploadForm.tags.trim(),
      description: uploadForm.description.trim()
    })
    pickedFile.value = null
    uploadForm.title = ''
    uploadForm.tags = ''
    uploadForm.description = ''
    await load(1)
    toast(data?.deduped ? '这个文件之前传过，已定位到原记录' : '已上传到资源库')
  } catch (err) {
    toastError(err)
  } finally {
    uploading.value = false
  }
}

function startEdit(item) {
  editingId.value = editingId.value === item.id ? 0 : item.id
  editForm.title = item.title || ''
  editForm.sort = Number(item.sort) || 0
}

async function saveEdit(item) {
  if (!editForm.title.trim()) {
    toast('标题不能为空')
    return
  }
  savingEdit.value = true
  try {
    await api.put(`/media/${item.id}`, { title: editForm.title.trim(), sort: Number(editForm.sort) || 0 })
    editingId.value = 0
    await load()
    toast('已保存')
  } catch (err) {
    toastError(err)
  } finally {
    savingEdit.value = false
  }
}

async function toggleStatus(item) {
  const next = item.status === 'published' ? 'hidden' : 'published'
  try {
    await api.put(`/media/${item.id}`, { status: next })
    await load()
    toast(next === 'hidden' ? '已从资源库隐藏' : '已重新公开')
  } catch (err) {
    toastError(err)
  }
}

async function removeItem(item) {
  if (!(await confirmDialog({
    title: '删除资源',
    message: `删除「${item.title}」？文件会一并删除，前台链接将失效。`,
    confirmText: '删除',
    danger: true
  }))) return
  try {
    await api.del(`/media/${item.id}`)
    await reloadAfterRemove(items, page, load)
    toast('已删除')
  } catch (err) {
    toastError(err)
  }
}

// 缩略图用文件本身（图片类）或 thumbURL（视频/音频有封面时）。
function thumbOf(item) {
  if (item.thumbURL) return item.thumbURL
  return mediaTypeConfig(item.assetType).lightbox === 'image' ? item.fileURL : ''
}

onMounted(() => load(1))
</script>

<template>
  <div class="panel">
    <header class="panel-head panel-head--row">
      <div>
        <h2>媒体管理</h2>
        <p>资源库的 13 类媒体都在这里。上传后前台 /media 立即可见，隐藏则只保留在后台。</p>
      </div>
      <div class="admin-actions">
        <button class="btn btn-ghost btn-sm" type="button" @click="applyTypeFilter('')">刷新</button>
      </div>
    </header>

    <form class="settings-form" @submit.prevent="submitUpload">
      <div class="form-row">
        <div class="field">
          <label for="media-asset-type">资源类型</label>
          <SelectBox id="media-asset-type" v-model="uploadForm.assetType" :options="typeOptions" />
        </div>
        <div class="field">
          <label for="media-title">标题 <span class="hint">留空则用文件名</span></label>
          <input id="media-title" v-model="uploadForm.title" maxlength="200" placeholder="例如：秋日的窗台" />
        </div>
      </div>

      <div class="field">
        <label for="media-file">文件</label>
        <div class="media-upload-row">
          <button class="btn btn-ghost btn-sm" type="button" @click="fileInput?.click()">
            <Icon name="plus" :size="15" />
            选择文件
          </button>
          <span class="hint">{{ pickedFile ? pickedFile.name : '未选择文件' }}</span>
          <input ref="fileInput" class="hidden-file" type="file" :accept="uploadAccept" @change="onPickFile" />
        </div>
      </div>

      <div class="form-row">
        <div class="field">
          <label for="media-tags">标签 <span class="hint">逗号分隔，最多 6 个</span></label>
          <input id="media-tags" v-model="uploadForm.tags" maxlength="120" placeholder="壁纸, 秋日" />
        </div>
        <div class="field">
          <label for="media-desc">描述 <span class="hint">可选</span></label>
          <input id="media-desc" v-model="uploadForm.description" maxlength="200" placeholder="一句话说明这组资源" />
        </div>
      </div>

      <div class="form-actions">
        <button class="btn btn-primary btn-sm" type="submit" :disabled="uploading">
          {{ uploading ? '上传中…' : '上传到资源库' }}
        </button>
      </div>
    </form>

    <div class="admin-filters">
      <div class="tag-row">
        <button class="tag" :class="{ 'tag--active': typeFilter === '' }" type="button" @click="applyTypeFilter('')">全部类型</button>
        <button
          v-for="type in ASSET_TYPE_ORDER"
          :key="type"
          class="tag"
          :class="{ 'tag--active': typeFilter === type }"
          type="button"
          @click="applyTypeFilter(type)"
        >
          {{ MEDIA_TYPES[type].label }}
        </button>
      </div>
    </div>

    <p v-if="loading" class="muted loading-line">正在加载…</p>
    <EmptyState
      v-else-if="!items.length"
      icon="image"
      title="资源库还是空的"
      description="在上面选一个类型上传文件，它就会出现在这里和前台 /media。"
    />
    <div v-else class="content-list">
      <article v-for="item in items" :key="item.id" class="content-row">
        <div class="content-row-main">
          <div class="media-admin-head">
            <span class="media-admin-thumb">
              <img v-if="thumbOf(item)" :src="thumbOf(item)" :alt="item.title" loading="lazy" />
              <Icon v-else :name="mediaTypeConfig(item.assetType).icon" :size="20" />
            </span>
            <div>
              <strong class="content-row-title">{{ item.title }}</strong>
              <div class="content-row-meta">
                <span class="badge" :class="item.status === 'published' ? 'badge-live' : 'badge-draft'">
                  {{ item.status === 'published' ? '已发布' : '已隐藏' }}
                </span>
                <span>{{ mediaTypeConfig(item.assetType).label }}</span>
                <span v-if="item.size">{{ formatBytes(item.size) }}</span>
                <span v-if="item.width && item.height">{{ item.width }}×{{ item.height }}</span>
                <span>排序 {{ item.sort || 0 }}</span>
                <span>{{ item.viewCount || 0 }} 浏览 · {{ item.downloadCount || 0 }} 下载</span>
                <span><time :datetime="item.createdAt" :title="dateTimeShort(item.createdAt)">{{ timeAgo(item.createdAt) }}</time></span>
              </div>
            </div>
          </div>

          <form v-if="editingId === item.id" class="media-admin-edit" @submit.prevent="saveEdit(item)">
            <div class="field">
              <label :for="`media-edit-title-${item.id}`">标题</label>
              <input :id="`media-edit-title-${item.id}`" v-model="editForm.title" maxlength="200" />
            </div>
            <div class="field">
              <label :for="`media-edit-sort-${item.id}`">排序 <span class="hint">大者靠前</span></label>
              <input :id="`media-edit-sort-${item.id}`" v-model.number="editForm.sort" type="number" min="0" max="9999" />
            </div>
            <div class="form-actions">
              <button class="btn btn-ghost btn-sm" type="button" @click="editingId = 0">取消</button>
              <button class="btn btn-primary btn-sm" type="submit" :disabled="savingEdit">
                {{ savingEdit ? '保存中…' : '保存' }}
              </button>
            </div>
          </form>
        </div>

        <div class="content-row-actions">
          <a class="btn btn-ghost btn-sm" :href="`/media/${item.assetType}`" target="_blank" rel="noopener">前台</a>
          <template v-if="canManage(item)">
            <button class="btn btn-ghost btn-sm" type="button" @click="startEdit(item)">
              {{ editingId === item.id ? '收起' : '编辑' }}
            </button>
            <button class="btn btn-ghost btn-sm" type="button" @click="toggleStatus(item)">
              {{ item.status === 'published' ? '隐藏' : '公开' }}
            </button>
            <button class="icon-btn danger" type="button" aria-label="删除资源" @click="removeItem(item)">
              <Icon name="trash" :size="17" />
            </button>
          </template>
          <span v-else class="hint">只读</span>
        </div>
      </article>
    </div>
    <Pagination v-if="!loading" :page="page" :total="total" :page-size="LIST_PAGE_SIZE" @change="load" />
  </div>
</template>
