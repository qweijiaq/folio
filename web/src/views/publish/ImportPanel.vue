<script setup>
// 导入区面板：.md / .zip 解析、zip 图片批量上传（带本地哈希缓存）、章节/批量开关。
// 契约：与壳层共享 provide('publishModel') 的 reactive 模型，字段就地读写，
// 请求参数、时机、顺序与原 Publish.vue 内联实现一致；不用 props/emit，
// 因为导入结果（rawMarkdown/chapters/title/sectionTitle 等）直接被发布主流程消费。
import { flushTagInput } from '../write/shared'
import { inject } from 'vue'
import JSZip from 'jszip'
import { api } from '../../api/client'
import { auth } from '../../stores/auth'
import { toast, toastError } from '../../stores/toast'
import Icon from '../../components/Icon.vue'
import { extractFrontmatter, guessTitle, replaceImagePaths } from './parse'
import { sortChapterEntries } from './chapters'

const model = inject('publishModel')

// loadMarkdown 读取导入的 Markdown 内容并解析。
function loadMarkdown(text, fallbackTitle) {
  const parsed = extractFrontmatter(text)
  model.rawMarkdown = parsed.content || text
  model.title = parsed.title || guessTitle(text, fallbackTitle) || model.title
  // frontmatter 里的 tags / summary 以前被整体丢弃，从 Obsidian/Hexo 导入的内容要重填一遍。
  model.tags = []
  model.tagsUi.input = parsed.tags?.join(', ') || ''
  flushTagInput(model, model.tagsUi)
  if (parsed.summary && !model.abstract?.trim()) model.abstract = parsed.summary
}

// handleFile 处理选中的 Markdown 或 ZIP 文件。
async function handleFile(file) {
  if (!file || model.reading || model.uploading) return
  model.reading = true
  model.batchPublish = false
  model.abstract = ''
  model.tags = []
  model.tagsUi.input = ''
  model.sectionTitle = ''
  model.rawMarkdown = ''
  model.chapters = []
  model.title = ''
  model.fileName = file.name
  try {
    if (/\.md$/i.test(file.name)) {
      loadMarkdown(await file.text(), file.name.replace(/\.md$/i, ''))
      model.chapters = []
      model.zipImages = []
      model.imagesUploaded = true
      toast('Markdown 已读取')
      return
    }
    if (!/\.zip$/i.test(file.name)) {
      toast('只支持 .md 或 .zip 文件')
      return
    }
    const zip = await JSZip.loadAsync(file)
    const markdownFiles = Object.values(zip.files).filter((item) => !item.dir && /\.md$/i.test(item.name))
    const imageFiles = Object.values(zip.files).filter((item) => !item.dir && /\.(png|jpe?g|gif|webp)$/i.test(item.name))
    model.zipImages = imageFiles.map((item) => ({
      name: item.name.split('/').pop(),
      path: item.name,
      entry: item
    }))
    model.imagesUploaded = model.zipImages.length === 0
    model.uploadedCount = 0
    model.reusedCount = 0
    if (!markdownFiles.length) {
      toast('zip 里没有找到 Markdown 文件')
      return
    }
    const bookEntry = markdownFiles.find((item) => /(^|\/)book\.md$/i.test(item.name))
    // 自然序：chapters/2.md 必须排在 chapters/10.md 之前，localeCompare 的字典序会把 10 提到 2 前。
    const chapterEntries = sortChapterEntries(markdownFiles.filter((item) => item !== bookEntry))
    model.bookTitle = bookEntry ? guessTitle(await bookEntry.async('string'), file.name.replace(/\.zip$/i, '')) : ''

    if (bookEntry) {
      const list = []
      for (const entry of chapterEntries) {
        const text = await entry.async('string')
        list.push({
          name: entry.name,
          title: guessTitle(text, entry.name.replace(/\.md$/i, '')),
          content: extractFrontmatter(text).content
        })
      }
      model.chapters = list
      if (list.length) {
        loadMarkdown(list[0].content, list[0].title)
      } else {
        loadMarkdown(extractFrontmatter(await bookEntry.async('string')).content, model.bookTitle)
      }
      if (!model.sectionTitle.trim()) model.sectionTitle = model.bookTitle
    } else {
      const first = chapterEntries[0] || markdownFiles[0]
      loadMarkdown(await first.async('string'), first.name.replace(/\.md$/i, ''))
      model.chapters = []
    }

    if (chapterEntries.length > 1) {
      const list = []
      for (const entry of chapterEntries) {
        const text = await entry.async('string')
        list.push({
          name: entry.name,
          title: guessTitle(text, entry.name.replace(/\.md$/i, '')),
          content: extractFrontmatter(text).content
        })
      }
      model.chapters = list
    }

    model.batchPublish = model.chapters.length > 1
    if (model.zipImages.length) {
      toast(`已读取 ${markdownFiles.length} 个 Markdown、${model.zipImages.length} 张图片，正在自动上传…`)
      await uploadZipImages()
    } else {
      toast(`已读取 ${markdownFiles.length} 个 Markdown`)
    }
  } catch (err) {
    toastError(err)
  } finally {
    model.reading = false
  }
}

// onFile 响应文件输入框的选择事件。
async function onFile(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  await handleFile(file)
}

// onDrop 处理拖拽导入文件。
function onDrop(event) {
  const file = event.dataTransfer?.files?.[0]
  if (file) handleFile(file)
}

const IMAGE_CACHE_PREFIX = 'folio.publish.images.v1'

// imageCacheKey 生成导入图片缓存的键。
function imageCacheKey() {
  return `${IMAGE_CACHE_PREFIX}.${auth.user?.id || 'anon'}`
}

// loadImageCache 读取已上传图片的缓存映射。
function loadImageCache() {
  try {
    const raw = localStorage.getItem(imageCacheKey())
    const parsed = raw ? JSON.parse(raw) : {}
    return parsed && typeof parsed === 'object' && !Array.isArray(parsed) ? parsed : {}
  } catch {
    return {}
  }
}

// saveImageCache 保存已上传图片的缓存映射。
function saveImageCache(cache) {
  try {
    const entries = Object.entries(cache)
    const trimmed = entries.length > 600 ? Object.fromEntries(entries.slice(-600)) : cache
    localStorage.setItem(imageCacheKey(), JSON.stringify(trimmed))
  } catch {
    /* 缓存失败不影响上传 */
  }
}

// hashBlob 计算文件内容的哈希用于去重。
async function hashBlob(blob) {
  if (!globalThis.crypto?.subtle) return ''
  try {
    const digest = await crypto.subtle.digest('SHA-256', await blob.arrayBuffer())
    return Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, '0')).join('')
  } catch {
    return ''
  }
}

// uploadZipImages 上传 ZIP 中包含的图片并替换引用。
async function uploadZipImages() {
  if (!model.zipImages.length || model.uploading) return model.imagesUploaded
  model.uploading = true
  model.uploadedCount = 0
  model.reusedCount = 0
  model.imagesUploaded = false
  const failures = []
  const cache = loadImageCache()
  const seen = new Map()
  try {
    const map = {}
    for (const image of model.zipImages) {
      try {
        const blob = await image.entry.async('blob')
        const hash = await hashBlob(blob)
        let url = hash ? seen.get(hash) || cache[hash] : ''
        if (!url) {
          const ext = image.name.split('.').pop().toLowerCase()
          const type = ext === 'jpg' || ext === 'jpeg' ? 'image/jpeg' : `image/${ext}`
          const file = new File([blob], image.name, { type })
          const uploaded = await api.uploadImage(file)
          url = uploaded.url
          model.uploadedCount += 1
          if (hash) {
            seen.set(hash, url)
            cache[hash] = url
          }
        } else {
          model.reusedCount += 1
        }
        map[image.name] = url
        if (image.path) map[image.path] = url
      } catch (err) {
        failures.push(image.name)
      }
    }
    saveImageCache(cache)
    model.rawMarkdown = replaceImagePaths(model.rawMarkdown, map)
    model.chapters = model.chapters.map((chapter) => ({
      ...chapter,
      content: replaceImagePaths(chapter.content, map)
    }))
    if (failures.length) {
      toast(`有 ${failures.length} 张图片上传失败：${failures.slice(0, 3).join('、')}，请重试`)
      return false
    }
    model.imagesUploaded = true
    const processed = model.uploadedCount + model.reusedCount
    if (model.reusedCount) {
      toast(`已处理 ${processed} 张图片，其中 ${model.reusedCount} 张直接复用`)
    } else {
      toast(`已上传 ${model.uploadedCount} 张图片并替换路径`)
    }
    return true
  } catch (err) {
    toastError(err)
    return false
  } finally {
    model.uploading = false
  }
}
</script>

<template>
  <section class="publish-panel">
    <h2>导入内容</h2>
    <div class="field">
      <label>导入文件</label>
      <label class="publish-file-picker" for="publish-file" tabindex="0" role="button" @keydown.enter.prevent="$refs.filePicker.click()" @keydown.space.prevent="$refs.filePicker.click()" @dragover.prevent @drop.prevent="onDrop">
        <input ref="filePicker" id="publish-file" tabindex="-1" :disabled="model.reading || model.uploading" class="publish-file-input" type="file" accept=".md,.zip" @change="onFile" />
        <span class="publish-file-icon"><Icon name="cloud" :size="22" /></span>
        <span class="publish-file-text">
          <strong>{{ model.fileName || '选择 Markdown 或 zip 文件' }}</strong>
          <small>点击选择，或把文件拖到这里</small>
        </span>
        <span class="publish-file-action">选择文件</span>
      </label>
      <p class="hint">zip 支持 book.md + chapters/*.md + images/*，会自动读取章节和图片。</p>
    </div>
    <ol v-if="model.batchPublish && model.chapters.length > 1">
      <li v-for="chapter in model.chapters" :key="chapter.name">{{ chapter.title }}</li>
    </ol>
    <div v-else class="field">
      <label for="publish-content">正文 Markdown</label>
      <textarea id="publish-content" v-model="model.rawMarkdown" rows="9" placeholder="粘贴 Markdown，或上传 .md / .zip"></textarea>
    </div>
    <div v-if="model.zipImages.length" class="publish-images">
      <p>
        {{ model.imagesUploaded
          ? `已处理 ${model.uploadedCount + model.reusedCount} 张图片${model.reusedCount ? `（复用 ${model.reusedCount} 张）` : ''}`
          : `检测到 ${model.zipImages.length} 张图片` }}
      </p>
      <button class="btn btn-ghost btn-sm" type="button" :disabled="model.uploading" @click="uploadZipImages">
        {{ model.uploading ? `上传中 ${model.uploadedCount + model.reusedCount}/${model.zipImages.length}…` : model.imagesUploaded ? '重新上传图片' : '上传图片并替换路径' }}
      </button>
    </div>
    <p v-if="model.pendingImages && !model.uploading" class="hint publish-warn">
      还有图片是相对路径，发布会失败。请确认 zip 里的图片已上传，或把图片改成完整 URL。
    </p>
    <div v-if="model.chapters.length > 1" class="publish-images">
      <p>检测到 {{ model.chapters.length }} 个章节</p>
      <label class="checkbox">
        <input v-model="model.batchPublish" type="checkbox" />
        批量创建全部章节
      </label>
    </div>
  </section>
</template>
