<script setup>
import { ref } from 'vue'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import PanelDialog from '../../components/PanelDialog.vue'
import SelectBox from '../../components/SelectBox.vue'

const emit = defineEmits(['created', 'close'])
const days = ref(7)
const note = ref('')
const link = ref('')
const busy = ref(false)
const options = [1, 7, 30, 90].map(value => ({ value, label: value + ' 天' }))

async function create() {
  if (busy.value) return
  busy.value = true
  try {
    const { invite } = await api.post('/admin/invites', { note: note.value.trim() || '邀请注册', expiresInDays: days.value })
    link.value = window.location.origin + '/register?invite=' + encodeURIComponent(invite.code)
    emit('created')
  } catch (error) {
    toastError(error)
  } finally {
    busy.value = false
  }
}
async function copy() {
  try {
    await navigator.clipboard.writeText(link.value)
    toast('邀请链接已复制')
  } catch {
    toast('请手动复制邀请链接')
  }
}
</script>

<template>
  <PanelDialog title="邀请用户" :busy="busy" @close="emit('close')">
    <form v-if="!link" class="settings-form" @submit.prevent="create">
      <p class="hint">每个链接只能注册一次，可在邀请记录中撤销。</p>
      <div class="field">
        <label for="invite-note">备注</label>
        <input id="invite-note" v-model="note" maxlength="100" placeholder="选填" />
      </div>
      <div class="field">
        <label for="invite-days">有效期</label>
        <SelectBox id="invite-days" v-model="days" :options="options" />
      </div>
      <button class="btn btn-primary" type="submit" :disabled="busy">{{ busy ? '生成中…' : '生成邀请链接' }}</button>
    </form>
    <div v-else class="field" role="status">
      <label for="invite-url">一次性邀请链接</label>
      <input id="invite-url" :value="link" readonly @focus="$event.target.select()" />
      <button class="btn btn-primary" type="button" @click="copy">复制链接</button>
    </div>
  </PanelDialog>
</template>
