<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../../api/client'
import { auth } from '../../stores/auth'
import { toast, toastError } from '../../stores/toast'
import { confirmDialog } from '../../stores/confirm'
import { dateTimeShort, formatBytes, timeAgo, truncateMiddle } from '../../utils/format'
import { useGuardedAsync } from '../../composables/useRequest'
import EmptyState from '../../components/EmptyState.vue'
import Icon from '../../components/Icon.vue'
import Pagination from '../../components/Pagination.vue'
import { LIST_PAGE_SIZE, reloadAfterRemove } from './shared'

const emit = defineEmits(['loaded'])

const { run: guardedRun } = useGuardedAsync()

const loading = ref(true)
const images = ref([])
const imageQuery = ref('')
const imageUploading = ref(false)
const imageInput = ref(null)
const imagePage = ref(1)
const imageTotal = ref(0)

const isSuper = computed(() => auth.user?.role === 'super_admin')

// loadImages 加载图片资源列表。
async function loadImages(page = imagePage.value) {
  imagePage.value = page
  const { stale, value, error } = await guardedRun(({ signal }) =>
    api.get(
      '/images',
      {
        page,
        q: imageQuery.value.trim() || undefined,
        pageSize: LIST_PAGE_SIZE
      },
      { signal }
    )
  )
  if (stale) return
  if (error) {
    toastError(error)
  } else {
    images.value = value.items
    imageTotal.value = value.total
  }
  loading.value = false
  emit('loaded')
}

// searchImages 按关键词筛选图片。
function searchImages() {
  imagePage.value = 1
  loadImages(1)
}

// onImagePick 上传选中的图片文件。
async function onImagePick(event) {
  const files = Array.from(event.target.files || [])
  event.target.value = ''
  if (!files.length) return
  imageUploading.value = true
  try {
    for (const file of files) {
      await api.uploadImage(file)
    }
    toast(`已上传 ${files.length} 张图片`)
    await loadImages()
  } catch (err) {
    toastError(err)
  } finally {
    imageUploading.value = false
  }
}

// copyImage 复制图片地址。
async function copyImage(image) {
  try {
    await navigator.clipboard.writeText(new URL(image.url, window.location.origin).href)
    toast('图片链接已复制')
  } catch {
    toast('复制失败', 'error')
  }
}

// removeImage 删除指定图片。
async function removeImage(image) {
  if (!(await confirmDialog({ title: '删除图片', message: `删除图片「${image.filename}」？仍有引用时将保留图片。`, confirmText: '删除', danger: true }))) return
  try {
    await api.del(`/images/${image.id}`)
    await reloadAfterRemove(images, imagePage, loadImages)
    toast('图片已删除')
  } catch (err) {
    toastError(err)
  }
}

onMounted(() => loadImages(1))
</script>

<template>
  <div class="panel">
    <header class="panel-head panel-head--row">
      <div>
        <h2>图片列表</h2>
        <p>{{ isSuper ? '全站上传的图片，可以复制链接、下载或删除。' : '你上传的图片，可以复制链接、下载或删除。' }}</p>
      </div>
      <div class="admin-actions">
        <form class="admin-search" @submit.prevent="searchImages">
          <input v-model="imageQuery" type="search" placeholder="搜索文件名" />
          <button class="btn btn-ghost btn-sm" type="submit">搜索</button>
        </form>
        <button class="btn btn-primary btn-sm" type="button" :disabled="imageUploading" @click="imageInput?.click()">
          <Icon name="plus" :size="15" />
          {{ imageUploading ? '上传中…' : '上传图片' }}
        </button>
        <input
          ref="imageInput"
          class="hidden-file"
          type="file"
          accept="image/jpeg,image/png,image/gif,image/webp"
          multiple
          @change="onImagePick"
        />
      </div>
    </header>

    <p v-if="loading" class="muted loading-line">正在加载…</p>
    <EmptyState
      v-else-if="!images.length"
      icon="image"
      title="还没有图片"
      description="上传的图片会出现在这里，也可以直接粘进文章或文档。"
    >
      <button class="btn btn-primary btn-sm" type="button" @click="imageInput?.click()">上传第一张</button>
    </EmptyState>
    <div v-else class="image-grid">
      <article v-for="image in images" :key="image.id" class="image-card">
        <a :href="image.url" target="_blank" rel="noopener" class="image-thumb">
          <img :src="image.url" :alt="image.filename" loading="lazy" />
        </a>
        <div class="image-info">
          <strong :title="image.filename">{{ truncateMiddle(image.filename, 26) }}</strong>
          <span :title="dateTimeShort(image.createdAt)">{{ formatBytes(image.size) }} · {{ timeAgo(image.createdAt) }}</span>
          <span v-if="isSuper">@{{ image.user?.username }} · {{ image.user?.nickname }}</span>
        </div>
        <div class="image-actions">
          <button class="btn btn-ghost btn-sm" type="button" @click="copyImage(image)">复制链接</button>
          <a class="btn btn-ghost btn-sm" :href="image.url" :download="image.filename">下载</a>
          <button class="icon-btn danger" type="button" aria-label="删除图片" @click="removeImage(image)">
            <Icon name="trash" :size="16" />
          </button>
        </div>
      </article>
    </div>
    <Pagination v-if="!loading" :page="imagePage" :total="imageTotal" :page-size="LIST_PAGE_SIZE" @change="loadImages" />
  </div>
</template>
