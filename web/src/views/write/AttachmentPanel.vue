<script setup>
// 编辑器设置栏里的附件管理块（上传文件 / 添加链接 / 排序 / 移除）。
// 契约：form 直接传壳层的 reactive 表单对象引用，附件的增删排序就地改
// form.attachments，与拆分前壳层内联实现完全一致（不复制、不 emit）。
import { computed, nextTick, onBeforeUnmount, reactive, ref } from 'vue'
import { site } from '../../stores/site'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import { formatBytes, truncateMiddle } from '../../utils/format'
import Icon from '../../components/Icon.vue'

const props = defineProps({
  form: { type: Object, required: true }
})

const attachmentInput = ref(null)
const uploadButton = ref(null)
const transfer = ref(null)
const attachmentUploading = computed(() => !!transfer.value)
const percent = computed(() => Math.floor(transfer.value.ratio * 100))
const phase = computed(() => {
  if (transfer.value.cloud) return percent.value === 100 ? '等待云端确认' : '保存到云端'
  return percent.value === 100 ? '服务器处理中' : '上传到服务器'
})
let controller
let timer
function onCloudProgress({ detail }) {
  const current = transfer.value
  if (!current || detail?.type !== 'attachment.progress' || detail.id !== current.id || !detail.total) return
  current.cloud = true
  current.ratio = Math.min(1, detail.sent / detail.total)
}
function stopTracking() {
  clearInterval(timer)
  window.removeEventListener('folio:ws', onCloudProgress)
}
onBeforeUnmount(() => {
  controller?.abort()
  stopTracking()
})
const attachmentLinkOpen = ref(false)
const attachmentLink = reactive({ title: '', url: '' })

// uploadAttachments 上传选中的附件列表。
async function uploadAttachments(files) {
  if (!files.length || attachmentUploading.value) return
  if (props.form.attachments.length + files.length > 12) {
    toast('最多添加 12 个附件')
    return
  }
  if (site.maxAttachmentMB && files.some(file => file.size > site.maxAttachmentMB * 1024 * 1024)) {
    toast(`单个附件不能超过 ${site.maxAttachmentMB} MB`, 'error')
    return
  }
  controller = new AbortController()
  const { signal } = controller
  let added = 0
  window.addEventListener('folio:ws', onCloudProgress)
  timer = setInterval(() => {
    if (transfer.value) transfer.value.seconds = Math.floor((Date.now() - transfer.value.started) / 1000)
  }, 1000)
  try {
    for (const file of files) {
      if (props.form.attachments.length >= 12) break
      const id = crypto.getRandomValues(new Uint32Array(4)).join('-')
      transfer.value = {
        id, name: file.name, size: file.size, index: added + 1, count: files.length,
        ratio: 0, cloud: false, seconds: 0, started: Date.now()
      }
      const item = await api.uploadAttachment(file, {
        signal, uploadId: id,
        onProgress(ratio) {
          if (transfer.value?.id === id && !transfer.value.cloud) transfer.value.ratio = ratio
        }
      })
      if (signal.aborted) return
      props.form.attachments.push({ ...item, kind: 'file' })
      added += 1
    }
    if (added) toast(`已添加 ${added} 个附件`)
  } catch (err) {
    if (signal.aborted) {
      if (uploadButton.value) toast(added ? `已取消，保留已添加的 ${added} 个附件` : '已取消上传')
    } else toastError(err)
  } finally {
    stopTracking()
    controller = null
    transfer.value = null
    if (signal.aborted) await nextTick(() => uploadButton.value?.focus())
  }
}

// onAttachmentPick 响应附件文件选择。
function onAttachmentPick(event) {
  const files = Array.from(event.target.files || [])
  event.target.value = ''
  uploadAttachments(files)
}

// addAttachmentLink 将已有附件以链接形式插入正文。
function addAttachmentLink() {
  const url = attachmentLink.url.trim()
  if (!url) {
    toast('请填写附件链接')
    return
  }
  if (!/^https?:\/\//i.test(url)) {
    toast('附件链接需要以 http:// 或 https:// 开头', 'error')
    return
  }
  let title = attachmentLink.title.trim()
  if (!title) {
    try {
      title = new URL(url).hostname
    } catch {
      title = '外部链接'
    }
  }
  if (props.form.attachments.length >= 12) {
    toast('最多添加 12 个附件')
    return
  }
  props.form.attachments.push({ kind: 'link', title, url, size: 0, mime: '' })
  attachmentLink.title = ''
  attachmentLink.url = ''
  attachmentLinkOpen.value = false
  toast('已添加链接附件')
}

// removeAttachment 从文档移除指定附件。
function removeAttachment(index) {
  props.form.attachments.splice(index, 1)
}

// moveAttachment 调整附件在列表中的顺序。
function moveAttachment(index, delta) {
  const target = index + delta
  if (target < 0 || target >= props.form.attachments.length) return
  const list = [...props.form.attachments]
  ;[list[index], list[target]] = [list[target], list[index]]
  props.form.attachments = list
}
defineExpose({ uploading: attachmentUploading, get busy() { return attachmentUploading.value || attachmentLinkOpen.value } })
</script>

<template>
  <div class="field attachment-field">
    <div class="field-label-row">
      <label>附件 <span class="hint">最多 12 个<template v-if="site.maxAttachmentMB">，单个 ≤ {{ site.maxAttachmentMB }} MB</template></span></label>
      <button class="text-link" type="button" @click="attachmentLinkOpen = !attachmentLinkOpen">
        {{ attachmentLinkOpen ? '收起链接' : '+ 添加链接' }}
      </button>
    </div>
    <div v-if="form.attachments.length" class="attachment-editor-list">
      <div v-for="(item, index) in form.attachments" :key="`${item.kind}-${item.url}-${index}`" class="attachment-editor-row">
        <span class="attachment-editor-icon">
          <Icon :name="item.kind === 'link' ? 'link' : 'cloud'" :size="15" />
        </span>
        <span class="attachment-editor-main">
          <strong :title="item.title">{{ truncateMiddle(item.title, 26) }}</strong>
          <small>{{ item.kind === 'link' ? '外部链接' : formatBytes(item.size) }}</small>
        </span>
        <span class="attachment-editor-actions">
          <button type="button" title="上移" :disabled="index === 0" @click="moveAttachment(index, -1)">↑</button>
          <button type="button" title="下移" :disabled="index === form.attachments.length - 1" @click="moveAttachment(index, 1)">↓</button>
          <button type="button" title="移除" @click="removeAttachment(index)">×</button>
        </span>
      </div>
    </div>
    <div class="attachment-editor-actions-row">
      <button ref="uploadButton" class="btn btn-ghost btn-sm" type="button" :disabled="attachmentUploading" @click="attachmentInput?.click()">
        上传文件
      </button>
      <button v-if="transfer" class="text-link" type="button" @click="controller?.abort()">取消上传</button>
      <span v-else class="hint">PDF、Office、压缩包、Markdown、图片等</span>
    </div>
    <div v-if="transfer" class="attachment-upload">
      <div class="attachment-upload-line">
        <span :title="transfer.name">{{ truncateMiddle(transfer.name, 24) }}</span>
        <span v-if="transfer.count > 1">{{ transfer.index }} / {{ transfer.count }}</span>
      </div>
      <div class="attachment-upload-line">
        <span role="status">{{ phase }}</span>
        <strong v-if="percent < 100">{{ percent }}%</strong>
      </div>
      <div class="attachment-upload-track" role="progressbar"
           :aria-label="phase" :aria-valuenow="percent" aria-valuemin="0" aria-valuemax="100">
        <div :style="{ transform: 'scaleX(' + transfer.ratio + ')' }"></div>
      </div>
      <div class="attachment-upload-line hint">
        <span>{{ formatBytes(Math.floor(transfer.ratio * transfer.size)) }} / {{ formatBytes(transfer.size) }}</span>
        <span>{{ transfer.seconds }} 秒</span>
      </div>
    </div>
    <div v-if="attachmentLinkOpen" class="attachment-link-form">
      <input v-model="attachmentLink.title" maxlength="120" placeholder="链接名称（留空用域名）" />
      <input v-model="attachmentLink.url" placeholder="https://..." @keydown.enter.prevent="addAttachmentLink" />
      <button class="btn btn-primary btn-sm" type="button" @click="addAttachmentLink">添加</button>
    </div>
    <p v-if="form.attachments.length" class="hint">附件会显示在正文末尾，可拖动排序或删除。</p>
    <!-- 隐藏 input 随附件块一起迁移；display:none，不改变可见 DOM。 -->
    <input ref="attachmentInput" class="hidden-file" type="file" multiple @change="onAttachmentPick" />
  </div>
</template>
