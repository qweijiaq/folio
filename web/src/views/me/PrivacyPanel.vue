<script setup>
// 隐私与消息面板：挂载即拉 /me/settings 并发 loaded（对应原 loadTab 的 privacy 分支）。
import { onMounted, reactive, ref } from 'vue'
import { api } from '../../api/client'
import { auth } from '../../stores/auth'
import { toast, toastError } from '../../stores/toast'
import SelectBox from '../../components/SelectBox.vue'

const emit = defineEmits(['loaded'])

const loading = ref(true)
const savingPrivacy = ref(false)
const privacySettings = reactive({
  openFollow: true,
  openFans: true,
  openPrivateChat: true,
  openCommentMessage: true,
  openDiggMessage: true,
  openFollowMessage: true,
  openAccessMessage: true,
  emailNotify: false,
  openCollect: false,
  homeStyle: 'cover'
})

const homeStyleOptions = [
  { value: 'cover', label: '封面：保留顶部自动封面' },
  { value: 'compact', label: '紧凑：缩小头部高度' },
  { value: 'plain', label: '纯文字：不显示封面' }
]

async function loadPrivacySettings() {
  try {
    const data = await api.get('/me/settings')
    Object.assign(privacySettings, data.settings)
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
    emit('loaded')
  }
}

async function savePrivacySettings() {
  savingPrivacy.value = true
  try {
    const data = await api.put('/me/settings', { ...privacySettings })
    Object.assign(privacySettings, data.settings)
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
      <p>控制别人能看到什么，以及哪些互动会通知你。修改后立即生效。</p>
    </header>

    <p v-if="loading" class="muted loading-line">正在加载…</p>
    <form v-else class="settings-form" @submit.prevent="savePrivacySettings">
      <div class="settings-switches">
        <label class="switch-row">
          <input v-model="privacySettings.openFollow" type="checkbox" />
          <span>
            <strong>公开关注列表</strong>
            <small>关闭后，别人看不到你关注了谁，关注数量也会隐藏。</small>
          </span>
        </label>
        <label class="switch-row">
          <input v-model="privacySettings.openFans" type="checkbox" />
          <span>
            <strong>公开粉丝列表</strong>
            <small>关闭后，别人看不到你的粉丝，粉丝数量也会隐藏。</small>
          </span>
        </label>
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
        <label class="switch-row">
          <input v-model="privacySettings.openFollowMessage" type="checkbox" />
          <span>
            <strong>关注通知</strong>
            <small>关闭后，别人关注你时不再生成站内通知。</small>
          </span>
        </label>
        <label class="switch-row">
          <input v-model="privacySettings.openAccessMessage" type="checkbox" />
          <span>
            <strong>阅读申请通知</strong>
            <small>关闭后，私密文档的阅读申请和处理结果不再生成站内通知。</small>
          </span>
        </label>
        <label class="switch-row">
          <input v-model="privacySettings.emailNotify" type="checkbox" :disabled="!auth.user.email" />
          <span>
            <strong>邮件通知</strong>
            <small v-if="!auth.user.email">先在「账号安全」绑定邮箱，才能开启邮件通知。</small>
            <small v-else>评论、关注、阅读申请和处理结果会发送到 {{ auth.user.email }}；点赞不会发邮件。</small>
          </span>
        </label>
        <label class="switch-row">
          <input v-model="privacySettings.openCollect" type="checkbox" />
          <span>
            <strong>公开我的收藏夹</strong>
            <small>开启后，访客可以在你的公开主页看到收藏夹和已发布内容；默认保持私密。</small>
          </span>
        </label>
      </div>

      <div class="field">
        <label for="me-home-style">公开主页样式</label>
        <SelectBox id="me-home-style" v-model="privacySettings.homeStyle" :options="homeStyleOptions" />
        <span class="hint">只影响 `/u/{{ auth.user.username }}` 公开主页的头部。</span>
      </div>

      <div class="form-actions">
        <button class="btn btn-primary btn-sm" type="submit" :disabled="savingPrivacy">
          {{ savingPrivacy ? '保存中…' : '保存设置' }}
        </button>
      </div>
    </form>
  </div>
</template>
