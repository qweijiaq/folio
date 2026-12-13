<script setup>
// 我的收藏面板：收藏夹增删改 + 收藏移动/取消，挂载即加载并 emit loaded。
// T11 的提交守卫（guardBusy 重入丢弃 + 按钮 disabled）原样搬入。
import { computed, onMounted, ref } from 'vue'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import { confirmDialog } from '../../stores/confirm'
import { timeAgo, dateTimeShort } from '../../utils/format'
import { guardBusy } from '../../composables/useRequest'
import EmptyState from '../../components/EmptyState.vue'
import Icon from '../../components/Icon.vue'
import SelectBox from '../../components/SelectBox.vue'
import { docHref } from './shared'

const emit = defineEmits(['loaded'])

const loading = ref(true)
const favorites = ref([])
const folders = ref([])
const selectedFolderID = ref(null)
const newFolderName = ref('')
const editingFolderID = ref(0)
const folderNameDraft = ref('')
// 收藏夹写操作提交守卫：双击/回车连发时重入直接丢弃，按钮同步 :disabled。
const folderSaving = ref(false)
const renamingFolder = ref(false)

const folderSelectOptions = computed(() => folders.value.map((folder) => ({ value: folder.id, label: folder.name })))
const currentFolder = computed(
  () => folders.value.find((folder) => String(folder.id) === String(selectedFolderID.value)) || null
)

async function loadFavorites() {
  const folderData = await api.get('/favorite-folders')
  folders.value = folderData.items
  if (!folders.value.length) {
    favorites.value = []
    return
  }
  if (!folders.value.some((folder) => String(folder.id) === String(selectedFolderID.value))) {
    const preferred = folders.value.find((folder) => folder.isDefault) || folders.value[0]
    selectedFolderID.value = preferred.id
  }
  const data = await api.get('/me/favorites', { folderID: selectedFolderID.value, pageSize: 50 })
  favorites.value = data.items
}

async function init() {
  try {
    await loadFavorites()
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
    emit('loaded')
  }
}

async function selectFolder(folder) {
  if (String(folder.id) === String(selectedFolderID.value)) return
  selectedFolderID.value = folder.id
  editingFolderID.value = 0
  try {
    const data = await api.get('/me/favorites', { folderID: folder.id, pageSize: 50 })
    favorites.value = data.items
  } catch (err) {
    toastError(err)
  }
}

async function createFolder() {
  const name = newFolderName.value.trim()
  if (!name) {
    toast('请输入收藏夹名称')
    return
  }
  await guardBusy(folderSaving, async () => {
    try {
      const data = await api.post('/favorite-folders', { name })
      newFolderName.value = ''
      selectedFolderID.value = data.folder.id
      await loadFavorites()
      toast('收藏夹已创建')
    } catch (err) {
      toastError(err)
    }
  })
}

function startRenameFolder(folder) {
  editingFolderID.value = folder.id
  folderNameDraft.value = folder.name
}

function cancelRenameFolder() {
  editingFolderID.value = 0
  folderNameDraft.value = ''
}

async function saveFolderName(folder) {
  const name = folderNameDraft.value.trim()
  if (!name) {
    toast('收藏夹名称不能为空')
    return
  }
  await guardBusy(renamingFolder, async () => {
    try {
      await api.put(`/favorite-folders/${folder.id}`, { name })
      cancelRenameFolder()
      await loadFavorites()
      toast('收藏夹已重命名')
    } catch (err) {
      toastError(err)
    }
  })
}

async function removeFolder(folder) {
  if (!(await confirmDialog({ title: '删除收藏夹', message: `删除收藏夹「${folder.name}」？里面的收藏会移到默认收藏夹。`, confirmText: '删除', danger: true }))) return
  try {
    await api.del(`/favorite-folders/${folder.id}`)
    selectedFolderID.value = null
    await loadFavorites()
    toast('收藏夹已删除')
  } catch (err) {
    toastError(err)
  }
}

async function moveFavorite(doc, folderValue) {
  const folderID = Number(folderValue)
  if (!folderID) return
  try {
    await api.post(`/docs/${doc.id}/favorite`, { folderID })
    await loadFavorites()
    toast('已移动收藏')
  } catch (err) {
    toastError(err)
  }
}

async function removeFavorite(doc) {
  if (!(await confirmDialog({ title: '取消收藏', message: `取消收藏「${doc.title}」？`, confirmText: '取消收藏' }))) return
  try {
    await api.post(`/docs/${doc.id}/favorite`)
    await loadFavorites()
    toast('已取消收藏')
  } catch (err) {
    toastError(err)
  }
}

onMounted(init)
</script>

<template>
  <div class="panel">
    <header class="panel-head panel-head--row">
      <div>
        <h2>我的收藏</h2>
        <p>收藏是私密的。文章页点收藏会进入默认收藏夹，可以在这里整理到不同收藏夹。</p>
      </div>
      <form class="folder-create" @submit.prevent="createFolder">
        <input v-model="newFolderName" maxlength="20" placeholder="新收藏夹名称" :disabled="folderSaving" />
        <button class="btn btn-primary btn-sm" type="submit" :disabled="folderSaving" :aria-busy="folderSaving || undefined">
          {{ folderSaving ? '创建中…' : '新建收藏夹' }}
        </button>
      </form>
    </header>

    <div v-if="folders.length" class="folder-tools">
      <div class="folder-chips">
        <button
          v-for="folder in folders"
          :key="folder.id"
          class="tag"
          :class="{ 'tag--active': String(folder.id) === String(selectedFolderID) }"
          type="button"
          @click="selectFolder(folder)"
        >
          {{ folder.name }}
          <span class="tag-count">{{ folder.count }}</span>
        </button>
      </div>
      <div v-if="currentFolder && !currentFolder.isDefault" class="folder-manage">
        <template v-if="editingFolderID === currentFolder.id">
          <input v-model="folderNameDraft" class="folder-name-input" maxlength="20" :disabled="renamingFolder" />
          <button class="btn btn-ghost btn-sm" type="button" :disabled="renamingFolder" :aria-busy="renamingFolder || undefined" @click="saveFolderName(currentFolder)">
            {{ renamingFolder ? '保存中…' : '保存' }}
          </button>
          <button class="btn btn-ghost btn-sm" type="button" :disabled="renamingFolder" @click="cancelRenameFolder">取消</button>
        </template>
        <template v-else>
          <button class="text-link" type="button" @click="startRenameFolder(currentFolder)">重命名</button>
          <button class="text-link danger" type="button" @click="removeFolder(currentFolder)">删除收藏夹</button>
        </template>
      </div>
    </div>

    <p v-if="loading" class="muted loading-line">正在加载…</p>
    <EmptyState
      v-else-if="!favorites.length"
      icon="bookmark"
      title="这个收藏夹还是空的"
      description="在文章或文档底部点一下收藏，它就会出现在这里。"
    >
      <RouterLink to="/articles" class="btn btn-ghost btn-sm">去读点什么</RouterLink>
    </EmptyState>
    <div v-else class="content-list">
      <article v-for="doc in favorites" :key="doc.id" class="content-row">
        <div class="content-row-main">
          <RouterLink :to="docHref(doc)" class="content-row-title">{{ doc.title }}</RouterLink>
          <div class="content-row-meta">
            <span>{{ doc.kind === 'doc' ? '文档' : '文章' }}</span>
            <span v-if="doc.category">{{ doc.category.name }}</span>
            <span>{{ doc.author?.nickname }}</span>
            <span><time :datetime="doc.updatedAt" :title="dateTimeShort(doc.updatedAt)">{{ timeAgo(doc.updatedAt) }}</time></span>
          </div>
        </div>
        <div class="content-row-actions">
          <SelectBox
            class="folder-select"
            :model-value="selectedFolderID"
            :options="folderSelectOptions"
            aria-label="移动到收藏夹"
            @update:model-value="moveFavorite(doc, $event)"
          />
          <button class="icon-btn danger" type="button" aria-label="取消收藏" @click="removeFavorite(doc)">
            <Icon name="trash" :size="16" />
          </button>
        </div>
      </article>
    </div>
  </div>
</template>
