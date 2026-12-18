<script setup>
// 编辑器设置栏里的附件管理块（上传文件 / 添加链接 / 排序 / 移除）。
// 契约：form 直接传壳层的 reactive 表单对象引用，附件的增删排序就地改
// form.attachments，与拆分前壳层内联实现完全一致（不复制、不 emit）。
import { reactive, ref } from 'vue'
import { site } from '../../stores/site'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import { formatBytes, truncateMiddle } from '../../utils/format'
import Icon from '../../components/Icon.vue'

const props = defineProps({
  form: { type: Object, required: true }
})

const attachmentInput = ref(null)
const attachmentUploading = ref(false)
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
  attachmentUploading.value = true
  try {
    let added = 0
    for (const file of files) {
      if (props.form.attachments.length >= 12) break
      const item = await api.uploadAttachment(file)
      props.form.attachments.push({ ...item, kind: 'file' })
      added += 1
    }
    if (added) toast(`已添加 ${added} 个附件`)
  } catch (err) {
    toastError(err)
  } finally {
    attachmentUploading.value = false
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
defineExpose({ get busy() { return attachmentUploading.value || attachmentLinkOpen.value } })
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
      <button class="btn btn-ghost btn-sm" type="button" :disabled="attachmentUploading" @click="attachmentInput?.click()">
        {{ attachmentUploading ? '上传中…' : '上传文件' }}
      </button>
      <span class="hint">PDF、Office、压缩包、Markdown、图片等</span>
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
