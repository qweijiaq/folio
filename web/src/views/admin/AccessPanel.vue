<script setup>
const props = defineProps({ invitesOnly: Boolean })
import { onMounted, reactive, ref } from 'vue'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import { confirmDialog } from '../../stores/confirm'
import { mergeSite } from '../../stores/site'
import { dateTimeShort, formatCodeGroups, timeAgo } from '../../utils/format'
import { useGuardedAsync } from '../../composables/useRequest'

const emit = defineEmits(['loaded', 'saved'])

const accessGuard = useGuardedAsync()
const invitesGuard = useGuardedAsync()

const loading = ref(true)
const failed = ref(false)
const invites = ref([])
const accessForm = reactive({
  allowRegister: true,
  loginCaptcha: false,
  qqLogin: false
})
const accessInfo = reactive({
  qqConfigured: false
})
const savingAccess = ref(false)
defineExpose({ savingAccess })


// loadAccess 加载站点访问控制设置。
async function loadAccess() {
  const { stale, value, error } = await accessGuard.run(({ signal }) => api.get('/admin/access', undefined, { signal }))
  if (stale) return
  if (error) { failed.value = true; return toastError(error) }
  accessForm.allowRegister = Boolean(value.allowRegister)
  accessForm.loginCaptcha = Boolean(value.loginCaptcha)
  accessForm.qqLogin = Boolean(value.qqLogin)
  accessInfo.qqConfigured = Boolean(value.qqConfigured)
}

// loadInvites 加载邀请码列表。
async function loadInvites() {
  const { stale, value, error } = await invitesGuard.run(({ signal }) => api.get('/admin/invites', undefined, { signal }))
  if (stale) return
  if (error) { failed.value = true; return toastError(error) }
  invites.value = value.items
}

// loadAll 按视图加载注册设置或邀请记录。
async function loadAll() {
  loading.value = true
  failed.value = false
  try {
    await (props.invitesOnly ? loadInvites() : loadAccess())
  } finally {
    loading.value = false
    emit('loaded')
  }
}

// saveAccess 保存访问控制设置。
async function saveAccess() {
  if (savingAccess.value) return
  savingAccess.value = true
  try {
    const data = await api.put('/admin/access', {
      allowRegister: accessForm.allowRegister,
      loginCaptcha: accessForm.loginCaptcha,
      qqLogin: accessForm.qqLogin
    })
    accessForm.allowRegister = Boolean(data.access?.allowRegister)
    accessForm.qqLogin = Boolean(data.access?.qqLogin)
    accessInfo.qqConfigured = Boolean(data.access?.qqConfigured)
    if (data.site) mergeSite(data.site)
    toast('注册设置已保存')
    emit('saved')
  } catch (err) {
    toastError(err)
  } finally {
    savingAccess.value = false
  }
}

// inviteLink 生成邀请码的注册链接。
function inviteLink(code) {
  return `${window.location.origin}/register?invite=${code}`
}

// copyInvite 复制邀请码链接。
async function copyInvite(invite) {
  try {
    await navigator.clipboard.writeText(inviteLink(invite.code))
    toast('邀请链接已复制')
  } catch {
    toast('复制失败，请手动复制邀请码', 'error')
  }
}

// removeInvite 删除指定邀请码。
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

// inviteStatusLabel 返回邀请码状态的展示文案。
function inviteStatusLabel(status) {
  return { active: '可邀请', used: '已使用', expired: '已过期' }[status] || status
}

onMounted(loadAll)
</script>

<template>
  <div :class="{ panel: invitesOnly }">
    <header v-if="invitesOnly" class="panel-head">
      <h2>邀请记录</h2>
    </header>

    <p v-if="loading" class="muted loading-line">正在加载…</p>
    <button v-else-if="failed" type="button" class="btn btn-ghost" @click="loadAll">重新加载</button>
    <template v-else>
      <form v-if="!invitesOnly" class="settings-form" @submit.prevent="saveAccess">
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
          <label class="switch-row">
            <input v-model="accessForm.loginCaptcha" type="checkbox" />
            <span>
              <strong>登录图形验证码</strong>
              <small>开启后，密码登录和发送邮箱验证码前都需输入图片字符。</small>
            </span>
          </label>
        </div>
        <div class="form-actions">
          <button class="btn btn-primary btn-sm" type="submit" :disabled="savingAccess">
            {{ savingAccess ? '保存中…' : '保存注册设置' }}
          </button>
        </div>
      </form>

      <template v-else>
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

      </template>
    </template>
  </div>
</template>
