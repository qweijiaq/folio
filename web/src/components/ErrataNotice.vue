<script setup>
import { onMounted, ref, watch } from 'vue'
import { api } from '../api/client'
import { auth } from '../stores/auth'
import { toast, toastError } from '../stores/toast'
import { guardBusy } from '../composables/useRequest'
import Icon from './Icon.vue'

// 文章勘误：底部“报告错误”入口 + 顶部“本文有 N 条已修复勘误”提示条。
// open 记录公众不可见，只展示 fixed；报告人身份一律不显示（“一位读者”）。
const props = defineProps({
  docId: { type: Number, required: true }
})

const fixed = ref([])
const open = ref(false)
const excerpt = ref('')
const content = ref('')
const submitting = ref(false)
const dismissed = ref(false)

const canReport = () => Boolean(auth.user)

async function load() {
  try {
    const data = await api.get('/errata', { documentID: props.docId })
    fixed.value = (data.items || []).filter((e) => e.status === 'fixed')
  } catch {
    fixed.value = []
  }
}

function openForm() {
  if (!canReport()) {
    toast('登录后可报告错误', 'info')
    return
  }
  // 预填当前选中文本作为摘录。
  const selection = (typeof window !== 'undefined' ? window.getSelection?.()?.toString() : '') || ''
  excerpt.value = selection.slice(0, 300)
  content.value = ''
  open.value = true
}

async function submit() {
  if (!content.value.trim()) {
    toast('请描述问题', 'info')
    return
  }
  await guardBusy(submitting, async () => {
    try {
      await api.post('/errata', {
        documentID: props.docId,
        excerpt: excerpt.value.trim(),
        content: content.value.trim()
      })
      toast('已提交，感谢反馈')
      open.value = false
    } catch (err) {
      toastError(err)
    }
  })
}

function dismiss() {
  dismissed.value = true
  try {
    window.localStorage.setItem(`folio-errata-dismissed-${props.docId}`, '1')
  } catch {
    /* localStorage 不可用时仅本会话内隐藏 */
  }
}

watch(() => props.docId, load)
onMounted(() => {
  try {
    dismissed.value = window.localStorage.getItem(`folio-errata-dismissed-${props.docId}`) === '1'
  } catch {
    dismissed.value = false
  }
  load()
})
</script>

<template>
  <div class="errata">
    <div v-if="fixed.length && !dismissed" class="errata-banner">
      <Icon name="info" :size="15" />
      <span>本文有 {{ fixed.length }} 条已修复勘误</span>
      <button type="button" class="errata-link" @click="dismiss">知道了</button>
    </div>

    <details v-if="fixed.length" class="errata-fixed">
      <summary>查看已修复勘误（{{ fixed.length }}）</summary>
      <ul>
        <li v-for="e in fixed" :key="e.id">
          <span v-if="e.excerpt" class="errata-excerpt">「{{ e.excerpt }}」</span>
          <span>{{ e.content }}</span>
          <span class="errata-by">— 一位读者</span>
        </li>
      </ul>
    </details>

    <button type="button" class="errata-report" @click="openForm">
      <Icon name="info" :size="14" /> 报告错误
    </button>

    <Transition name="lightbox-fade">
      <div v-if="open" class="errata-modal" role="dialog" aria-modal="true" aria-label="报告错误" @click.self="open = false">
        <div class="errata-modal-panel">
          <h3>报告错误</h3>
          <label class="errata-field">
            <span>选中的原文（可选）</span>
            <input v-model="excerpt" type="text" maxlength="300" placeholder="选中正文后会自动带上" />
          </label>
          <label class="errata-field">
            <span>问题描述</span>
            <textarea v-model="content" rows="4" maxlength="1000" placeholder="哪里有问题？"></textarea>
          </label>
          <div class="errata-modal-actions">
            <button type="button" class="btn btn-sm" @click="open = false">取消</button>
            <button type="button" class="btn btn-primary btn-sm" :disabled="submitting" @click="submit">提交</button>
          </div>
        </div>
      </div>
    </Transition>
  </div>
</template>
