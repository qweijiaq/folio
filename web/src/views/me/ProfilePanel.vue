<script setup>
import { onMounted, reactive, ref } from 'vue'
import { api } from '../../api/client'
import { auth, refreshMe } from '../../stores/auth'
import { toast, toastError } from '../../stores/toast'
import UserAvatar from '../../components/UserAvatar.vue'
const emit = defineEmits(['loaded'])

const profileForm = reactive({ nickname: '', bio: '' })
const savingProfile = ref(false)

// fillProfile 将用户资料填入编辑表单。
function fillProfile() {
  if (!auth.user) return
  profileForm.nickname = auth.user.nickname || ''
  profileForm.bio = auth.user.bio || ''
}

// saveProfile 保存个人资料。
async function saveProfile() {
  savingProfile.value = true
  try {
    await api.put('/me', {
      nickname: profileForm.nickname,
      bio: profileForm.bio
    })
    await refreshMe()
    fillProfile()
    toast('资料已保存')
  } catch (err) {
    toastError(err)
  } finally {
    savingProfile.value = false
  }
}

onMounted(() => {
  fillProfile()
  emit('loaded')
})
</script>

<template>
  <div class="panel">
    <header class="panel-head">
      <h2>个人资料</h2>
      <p>头像会根据用户名自动生成，所以只需要维护文字资料。</p>
    </header>
    <div class="profile-setting">
      <div class="profile-setting-avatar">
        <UserAvatar :username="auth.user.username" :nickname="profileForm.nickname" :size="88" />
        <span>自动生成的头像</span>
      </div>
      <form class="profile-form" @submit.prevent="saveProfile">
        <div class="form-row">
          <div class="field">
            <label for="me-username">用户名</label>
            <input id="me-username" :value="auth.user.username" type="text" disabled />
            <span class="hint">用户名不可修改</span>
          </div>
          <div class="field">
            <label for="me-nickname">昵称</label>
            <input id="me-nickname" v-model="profileForm.nickname" type="text" maxlength="24" />
          </div>
        </div>
        <div class="field">
          <label for="me-bio">简介</label>
          <textarea id="me-bio" v-model="profileForm.bio" rows="3" maxlength="120" placeholder="一句话介绍自己…"></textarea>
          <span class="hint">{{ profileForm.bio.length }} / 120</span>
        </div>
        <div class="form-actions">
          <button class="btn btn-primary btn-sm" type="submit" :disabled="savingProfile">
            {{ savingProfile ? '保存中…' : '保存资料' }}
          </button>
        </div>
      </form>
    </div>

  </div>
</template>
