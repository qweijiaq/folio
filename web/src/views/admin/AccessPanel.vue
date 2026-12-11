<script setup>
import { onMounted, reactive, ref } from 'vue'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import { confirmDialog } from '../../stores/confirm'
import { mergeSite } from '../../stores/site'
import { dateTimeShort, formatCodeGroups, timeAgo } from '../../utils/format'
import { useGuardedAsync } from '../../composables/useRequest'
import SelectBox from '../../components/SelectBox.vue'

const emit = defineEmits(['loaded'])

// loadAccess 与 loadInvites 并发跑，各自一个守卫实例，互不取消。
const accessGuard = useGuardedAsync()
const invitesGuard = useGuardedAsync()

const loading = ref(true)
const invites = ref([])
const inviteNote = ref('')
const inviteDays = ref(7)
const creatingInvite = ref(false)
const accessForm = reactive({
  allowRegister: true,
  qqLogin: false
})
const accessInfo = reactive({
  qqConfigured: false
})
const savingAccess = ref(false)

const inviteDayOptions = [1, 7, 30, 90].map((days) => ({ value: days, label: `${days} 天` }))

async function loadAccess() {
  const { stale, value, error } = await accessGuard.run(({ signal }) => api.get('/admin/access', undefined, { signal }))
  if (stale) return
  if (error) return toastError(error)
  accessForm.allowRegister = Boolean(value.allowRegister)
  accessForm.qqLogin = Boolean(value.qqLogin)
  accessInfo.qqConfigured = Boolean(value.qqConfigured)
}

async function loadInvites() {
  const { stale, value, error } = await invitesGuard.run(({ signal }) => api.get('/admin/invites', undefined, { signal }))
  if (stale) return
  if (error) return toastError(error)
  invites.value = value.items
}

async function loadAll() {
  try {
    await Promise.all([loadAccess(), loadInvites()])
  } finally {
    loading.value = false
    emit('loaded')
  }
}

async function saveAccess() {
  savingAccess.value = true
  try {
    const data = await api.put('/admin/access', {
      allowRegister: accessForm.allowRegister,
      qqLogin: accessForm.qqLogin
    })
    accessForm.allowRegister = Boolean(data.access?.allowRegister)
    accessForm.qqLogin = Boolean(data.access?.qqLogin)
    accessInfo.qqConfigured = Boolean(data.access?.qqConfigured)
    if (data.site) mergeSite(data.site)
    toast('注册设置已保存')
  } catch (err) {
    toastError(err)
  } finally {
    savingAccess.value = false
  }
}

async function createInvite() {
  creatingInvite.value = true
  try {
    await api.post('/admin/invites', {
      note: inviteNote.value.trim() || '邀请注册',
      expiresInDays: Number(inviteDays.value) || 7
    })
    inviteNote.value = ''
    await loadInvites()
    toast('邀请链接已生成')
  } catch (err) {
    toastError(err)
  } finally {
    creatingInvite.value = false
  }
}

function inviteLink(code) {
  return `${window.location.origin}/register?invite=${code}`
}

async function copyInvite(invite) {
  try {
    await navigator.clipboard.writeText(inviteLink(invite.code))
    toast('邀请链接已复制')
  } catch {
    toast('复制失败，请手动复制邀请码', 'error')
  }
}

async function removeInvite(invite) {
  if (!(await confirmDialog({ title: '撤销邀请码', message: `撤销这个邀请码？${invite.note || ''}`, confirmText: '撤销', danger: true }))) return
  try {
    await api.del(`/admin/invites/${invite.id}`)
    await loadInvites()
    toast('邀请码已撤销')
  } catch (err) {
    toastError(err)
  }
}

function inviteStatusLabel(status) {
  return { active: '可邀请', used: '已使用', expired: '已过期' }[status] || status
}

onMounted(loadAll)
</script>

<template>
  <div class="panel">
    <header class="panel-head">
      <h2>注册与邀请</h2>
      <p>控制谁能注册、是否显示 QQ 登录，并为特定的人生成一次性邀请链接。</p>
    </header>

    <p v-if="loading" class="muted loading-line">正在加载注册设置…</p>
    <template v-else>
      <form class="settings-form" @submit.prevent="saveAccess">
        <div class="settings-switches">
          <label class="switch-row">
            <input v-model="accessForm.allowRegister" type="checkbox" />
            <span>
              <strong>允许公开注册</strong>
              <small>关闭后注册页不再接受任何人直接注册；现有用户不受影响，邀请链接和管理员直接创建用户仍然可用。</small>
            </span>
          </label>
          <label class="switch-row" :class="{ 'is-disabled': !accessInfo.qqConfigured }">
            <input v-model="accessForm.qqLogin" type="checkbox" :disabled="!accessInfo.qqConfigured" />
            <span>
              <strong>显示 QQ 登录</strong>
              <small v-if="accessInfo.qqConfigured">配置好 QQ 互联凭据后，可以在这里随时关闭或重新开启；关闭后登录页会隐藏 QQ 登录按钮。</small>
              <small v-else>尚未配置 QQ 互联凭据，暂时无法开启。申请并配置 FOLIO_QQ_APP_ID、FOLIO_QQ_APP_KEY、FOLIO_QQ_REDIRECT 后重启服务即可。</small>
            </span>
          </label>
        </div>
        <div class="form-actions">
          <button class="btn btn-primary btn-sm" type="submit" :disabled="savingAccess">
            {{ savingAccess ? '保存中…' : '保存开关' }}
          </button>
        </div>
      </form>

      <p class="hint access-flow-hint">邀请流程：关闭公开注册 → 生成邀请码 → 复制链接发给对方。邀请码只能使用一次，过期后自动失效。</p>
      <section class="admin-tool-card access-invite-card">
        <header class="admin-tool-head">
          <div>
            <h3>生成邀请链接</h3>
            <p>生成一次性邀请链接。适合关闭注册后只邀请朋友加入。</p>
          </div>
        </header>
        <form class="invite-form" @submit.prevent="createInvite">
          <input v-model="inviteNote" maxlength="100" placeholder="备注，例如「给阿林」" />
          <SelectBox v-model="inviteDays" class="invite-days" :options="inviteDayOptions" aria-label="有效期" />
          <button class="btn btn-primary btn-sm" type="submit" :disabled="creatingInvite">
            {{ creatingInvite ? '生成中…' : '生成邀请' }}
          </button>
        </form>
        <p v-if="!invites.length" class="hint">还没有邀请码。</p>
        <div v-else class="invite-list">
          <div v-for="invite in invites" :key="invite.id" class="invite-row">
            <span class="badge" :class="invite.status === 'active' ? 'badge-live' : ''">{{ inviteStatusLabel(invite.status) }}</span>
            <span class="invite-main">
              <strong>{{ invite.note || '邀请注册' }}</strong>
              <code v-if="invite.status === 'active'" class="code-grouped invite-code" :title="inviteLink(invite.code)">
                {{ formatCodeGroups(invite.code) }}
              </code>
              <small v-else-if="invite.status === 'used'" :title="dateTimeShort(invite.usedAt)">
                {{ timeAgo(invite.usedAt) }}使用 · 使用者 {{ invite.usedByName || '（未知）' }} · 由 {{ invite.createdByName }} 创建
              </small>
              <small v-else :title="dateTimeShort(invite.expiresAt)">{{ timeAgo(invite.expiresAt) }}过期 · 由 {{ invite.createdByName }} 创建</small>
            </span>
            <template v-if="invite.status === 'active'">
              <button class="text-link" type="button" @click="copyInvite(invite)">复制链接</button>
              <button class="text-link danger" type="button" @click="removeInvite(invite)">撤销</button>
            </template>
          </div>
        </div>
      </section>

    </template>
  </div>
</template>
