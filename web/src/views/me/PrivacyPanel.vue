<script setup>
// 消息偏好面板：挂载即拉 /me/settings 并发 loaded（对应原 loadTab 的 privacy 分支）。
import { onMounted, reactive, ref } from 'vue'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'

const emit = defineEmits(['loaded'])

const loading = ref(true)
const savingPrivacy = ref(false)
const privacySettings = reactive({
  openPrivateChat: true,
  openCommentMessage: true,
  openDiggMessage: true,
})


// loadPrivacySettings 加载隐私设置。
async function loadPrivacySettings() {
  try {
    const data = await api.get('/me/settings')
    for (const key of Object.keys(privacySettings)) privacySettings[key] = data.settings[key]
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
    emit('loaded')
  }
}

// savePrivacySettings 保存隐私设置。
async function savePrivacySettings() {
  savingPrivacy.value = true
  try {
    const data = await api.put('/me/settings', { ...privacySettings })
    for (const key of Object.keys(privacySettings)) privacySettings[key] = data.settings[key]
    toast('隐私与消息设置已保存')
  } catch (err) {
    toastError(err)
  } finally {
    savingPrivacy.value = false
  }
}

onMounted(loadPrivacySettings)
</script>

<template>
  <div class="panel">
    <header class="panel-head">
      <h2>隐私与消息</h2>
      <p>选择是否接收私信，以及哪些互动需要通知你。</p>
    </header>

    <p v-if="loading" class="muted loading-line">正在加载…</p>
    <form v-else class="settings-form" @submit.prevent="savePrivacySettings">
      <div class="settings-switches">
        <label class="switch-row">
          <input v-model="privacySettings.openPrivateChat" type="checkbox" />
          <span>
            <strong>允许接收私信</strong>
            <small>关闭后，别人无法再给你发送新的私信，已有对话仍可查看。</small>
          </span>
        </label>
        <label class="switch-row">
          <input v-model="privacySettings.openCommentMessage" type="checkbox" />
          <span>
            <strong>评论与回复通知</strong>
            <small>关闭后，别人评论你的内容时不再生成站内通知。</small>
          </span>
        </label>
        <label class="switch-row">
          <input v-model="privacySettings.openDiggMessage" type="checkbox" />
          <span>
            <strong>点赞通知</strong>
            <small>关闭后，别人点赞你的内容时不再生成站内通知。</small>
          </span>
        </label>
      </div>

      <div class="form-actions">
        <button class="btn btn-primary btn-sm" type="submit" :disabled="savingPrivacy">
          {{ savingPrivacy ? '保存中…' : '保存设置' }}
        </button>
      </div>
    </form>
  </div>
</template>
