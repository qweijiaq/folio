<script setup>
// 账号安全面板：改密、绑定邮箱、登录设备与最近登录记录，挂载即加载并 emit loaded。
// emailEnabled 仍由壳层在 onMounted 拉取（保持原请求时机），以 prop 传入。
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../../api/client'
import { auth, logoutLocal, refreshMe } from '../../stores/auth'
import { toast, toastError } from '../../stores/toast'
import { confirmDialog } from '../../stores/confirm'
import { dateTimeShort, formatCodeGroups, timeAgo } from '../../utils/format'
import EmailCode from '../../components/EmailCode.vue'
import PasswordInput from '../../components/PasswordInput.vue'
import SelectBox from '../../components/SelectBox.vue'

const props = defineProps({
  emailEnabled: { type: Boolean, default: false }
})
const emit = defineEmits(['loaded'])

const router = useRouter()

const passwordForm = reactive({ oldPassword: '', newPassword: '', confirm: '' })
const emailForm = reactive({ email: '', code: '' })
const savingPassword = ref(false)
const savingEmail = ref(false)
const loginRecords = ref([])
const sessions = ref([])
const sessionsLoading = ref(false)
const sessionBusy = ref(0)

// 长期 API 令牌：给脚本/外部工具（illustrated-book 等）用。明文只在创建时出现一次。
const canIssue = computed(() => ['super_admin', 'admin'].includes(auth.user?.role))
const apiTokens = ref([])
const apiTokensLoading = ref(false)
const apiTokenBusy = ref(false)
const newTokenLabel = ref('')
const newTokenExpires = ref(365)
const tokenExpireOptions = [
  { value: 90, label: '90 天' },
  { value: 365, label: '1 年' },
  { value: 730, label: '2 年' }
]
const freshToken = ref('') // 刚创建的明文 token，仅展示一次

async function loadApiTokens() {
  apiTokensLoading.value = true
  try {
    const data = await api.get('/me/api-tokens')
    apiTokens.value = data.items || []
  } catch (err) {
    toastError(err)
  } finally {
    apiTokensLoading.value = false
  }
}

// createApiToken 创建新的 API 访问令牌。
async function createApiToken() {
  apiTokenBusy.value = true
  try {
    const data = await api.post('/me/api-tokens', {
      label: newTokenLabel.value.trim() || 'API 令牌',
      expiresInDays: Number(newTokenExpires.value) || 365
    })
    freshToken.value = data.token
    newTokenLabel.value = ''
    await loadApiTokens()
  } catch (err) {
    toastError(err)
  } finally {
    apiTokenBusy.value = false
  }
}

// revokeApiToken 撤销指定 API 令牌。
async function revokeApiToken(token) {
  if (!(await confirmDialog({ title: '吊销令牌', message: `吊销「${token.label}」？用它调用的脚本会立即失效。`, confirmText: '吊销', danger: true }))) return
  try {
    await api.del(`/me/api-tokens/${token.id}`)
    toast('已吊销')
    await loadApiTokens()
    await loadSessions()
  } catch (err) {
    toastError(err)
  }
}

// copyFreshToken 复制刚创建的令牌明文。
async function copyFreshToken() {
  try {
    await navigator.clipboard.writeText(freshToken.value)
    toast('已复制到剪贴板')
  } catch {
    toast('复制失败，请手动选择文本', 'error')
  }
}

const otherSessions = computed(() => sessions.value.filter((session) => !session.current).length)

// loadLoginRecords 加载登录记录。
async function loadLoginRecords() {
  try {
    const data = await api.get('/me/login-records')
    loginRecords.value = data.items
  } catch (err) {
    toastError(err)
  }
}

// loadSessions 加载活跃会话列表。
async function loadSessions() {
  sessionsLoading.value = true
  try {
    const data = await api.get('/me/sessions')
    sessions.value = data.items || []
  } catch (err) {
    toastError(err)
  } finally {
    sessionsLoading.value = false
  }
}

// changePassword 校验旧密码并修改密码。
async function changePassword() {
  if (!passwordForm.oldPassword || !passwordForm.newPassword) {
    toast('请填写原密码和新密码')
    return
  }
  if (passwordForm.newPassword !== passwordForm.confirm) {
    toast('两次输入的新密码不一致')
    return
  }
  if (passwordForm.newPassword.length < 6) {
    toast('新密码至少 6 位')
    return
  }
  savingPassword.value = true
  try {
    await api.put('/me/password', {
      oldPassword: passwordForm.oldPassword,
      newPassword: passwordForm.newPassword
    })
    passwordForm.oldPassword = ''
    passwordForm.newPassword = ''
    passwordForm.confirm = ''
    toast('密码已更新')
  } catch (err) {
    toastError(err)
  } finally {
    savingPassword.value = false
  }
}

// bindEmail 绑定并验证邮箱。
async function bindEmail() {
  const email = emailForm.email.trim()
  if (!email) {
    toast('请填写要绑定的邮箱')
    return
  }
  if (!emailForm.code.trim()) {
    toast('请填写邮箱验证码')
    return
  }
  savingEmail.value = true
  try {
    await api.put('/me/email', { email, code: emailForm.code.trim() })
    await refreshMe()
    emailForm.email = ''
    emailForm.code = ''
    toast('邮箱已绑定')
  } catch (err) {
    toastError(err)
  } finally {
    savingEmail.value = false
  }
}

// revokeSession 撤销指定登录会话。
async function revokeSession(session) {
  const label = session.device || '该设备'
  const question = session.current ? '退出当前设备后需要重新登录，继续？' : `退出「${label}」这个登录会话？`
  if (!(await confirmDialog({ title: '退出登录设备', message: question, confirmText: '退出', danger: true }))) return
  sessionBusy.value = session.id
  try {
    const data = await api.del(`/me/sessions/${session.id}`)
    if (data?.current) {
      logoutLocal()
      toast('已退出当前设备')
      router.push('/login')
      return
    }
    await loadSessions()
    toast('已退出该设备')
  } catch (err) {
    toastError(err)
  } finally {
    sessionBusy.value = 0
  }
}

// revokeOtherSessions 撤销除当前会话外的全部会话。
async function revokeOtherSessions() {
  if (!otherSessions.value) return
  if (!(await confirmDialog({ title: '退出其他设备', message: `退出其他 ${otherSessions.value} 个登录会话？`, confirmText: '退出', danger: true }))) return
  try {
    const data = await api.post('/me/sessions/revoke-others')
    await loadSessions()
    toast(`已退出 ${data?.revoked || 0} 个设备`)
  } catch (err) {
    toastError(err)
  }
}

// revokeAllSessions 撤销全部登录会话。
async function revokeAllSessions() {
  if (!(await confirmDialog({ title: '退出所有设备', message: '所有设备将退出登录，外部工具的 API 令牌也将失效。确定继续？', confirmText: '退出所有设备', danger: true }))) return
  try {
    await api.post('/me/sessions/revoke-all')
    logoutLocal()
    toast('已退出所有设备')
    router.push('/login')
  } catch (err) {
    toastError(err)
  }
}

// 原 loadTab 的 security 分支：两个列表并发拉取，全部结束（含失败）才揭开遮罩。
onMounted(async () => {
  await Promise.all([loadLoginRecords(), loadSessions(), loadApiTokens()])
  emit('loaded')
})
</script>

<template>
  <div class="panel">
    <header class="panel-head">
      <h2>账号安全</h2>
      <p>修改密码后当前设备保持登录，其他设备会退出。发现异常登录时可以立即撤销会话。</p>
    </header>
    <form class="security-form" @submit.prevent="changePassword">
      <div class="field">
        <label for="pwd-old">原密码</label>
        <PasswordInput id="pwd-old" v-model="passwordForm.oldPassword" autocomplete="current-password" />
      </div>
      <div class="form-row">
        <div class="field">
          <label for="pwd-new">新密码</label>
          <PasswordInput id="pwd-new" v-model="passwordForm.newPassword" autocomplete="new-password" />
        </div>
        <div class="field">
          <label for="pwd-confirm">确认新密码</label>
          <PasswordInput id="pwd-confirm" v-model="passwordForm.confirm" autocomplete="new-password" />
        </div>
      </div>
      <div class="form-actions">
        <button class="btn btn-primary btn-sm" type="submit" :disabled="savingPassword">
          {{ savingPassword ? '更新中…' : '更新密码' }}
        </button>
      </div>
    </form>

    <section class="email-bind">
      <header>
        <h3>邮箱</h3>
        <p>绑定邮箱后可以用验证码登录，也可以自助找回密码。更换邮箱同样需要验证。</p>
      </header>
      <dl v-if="auth.user.email" class="kv-list kv-list--compact email-current">
        <div class="kv-row">
          <dt>当前邮箱</dt>
          <dd><strong>{{ auth.user.email }}</strong></dd>
        </div>
      </dl>
      <p v-else class="email-current muted">还没有绑定邮箱。</p>
      <template v-if="emailEnabled">
        <div class="form-row email-bind-row">
          <div class="field">
            <label for="me-email">新邮箱</label>
            <input id="me-email" v-model="emailForm.email" type="email" autocomplete="email" placeholder="you@example.com" />
          </div>
          <div class="field">
            <label>验证码</label>
            <EmailCode v-model="emailForm.code" :email="emailForm.email" purpose="bind" />
          </div>
        </div>
        <div class="form-actions">
          <button class="btn btn-primary btn-sm" type="button" :disabled="savingEmail" @click="bindEmail">
            {{ savingEmail ? '绑定中…' : auth.user.email ? '更换邮箱' : '绑定邮箱' }}
          </button>
        </div>
      </template>
      <p v-else class="hint">站点未配置邮件服务，暂时不能绑定或验证邮箱。</p>
    </section>

    <section class="session-manager">
      <header>
        <h3>登录设备</h3>
        <p>每次登录都会生成一个会话。撤销后该设备的登录 token 立即失效。</p>
      </header>
      <p v-if="sessionsLoading" class="muted loading-line">正在加载登录设备…</p>
      <p v-else-if="!sessions.length" class="muted">还没有可管理的登录会话。</p>
      <ul v-else class="session-list">
        <li v-for="session in sessions" :key="session.id" class="session-row">
          <div class="session-main">
            <div class="session-device">
              <strong>{{ session.device || '未知设备' }}</strong>
              <span v-if="session.current" class="badge badge-live">当前设备</span>
            </div>
            <span class="session-meta">{{ session.ip || '未知 IP' }} · 最近活跃 {{ timeAgo(session.lastSeenAt) }}</span>
            <span class="session-ua">{{ session.userAgent || '没有浏览器信息' }}</span>
          </div>
          <button
            class="btn btn-ghost btn-sm"
            type="button"
            :disabled="sessionBusy === session.id"
            @click="revokeSession(session)"
          >
            {{ sessionBusy === session.id ? '退出中…' : '退出' }}
          </button>
        </li>
      </ul>
      <div v-if="sessions.length" class="session-actions">
        <button v-if="otherSessions" class="btn btn-ghost btn-sm" type="button" @click="revokeOtherSessions">
          退出其他设备
        </button>
        <button class="btn btn-ghost btn-sm session-danger" type="button" @click="revokeAllSessions">
          退出所有设备
        </button>
      </div>
    </section>

    <section v-if="canIssue || apiTokens.length" class="api-tokens">
      <header>
        <h3>外部工具授权</h3>
        <p>API 令牌与账号权限相同。退出其他设备不会中断外部工具。</p>
      </header>

      <div v-if="freshToken" class="api-token-fresh">
        <p><strong>新令牌只显示这一次，请立即复制保存：</strong></p>
        <code class="api-token-value code-grouped" :title="freshToken">{{ formatCodeGroups(freshToken) }}</code>
        <div class="form-actions">
          <button class="btn btn-primary btn-sm" type="button" @click="copyFreshToken">复制原始令牌</button>
          <button class="btn btn-ghost btn-sm" type="button" @click="freshToken = ''">我已保存</button>
        </div>
      </div>

      <div v-if="canIssue" class="api-token-create">
        <input v-model="newTokenLabel" maxlength="64" placeholder="令牌名称，例如 illustrated-book" aria-label="令牌名称" />
        <SelectBox
          id="api-token-expires"
          v-model="newTokenExpires"
          :options="tokenExpireOptions"
          aria-label="令牌有效期"
        />
        <button class="btn btn-primary btn-sm" type="button" :disabled="apiTokenBusy" @click="createApiToken">
          {{ apiTokenBusy ? '生成中…' : '生成令牌' }}
        </button>
      </div>

      <p v-if="apiTokensLoading" class="muted loading-line">正在加载令牌…</p>
      <p v-else-if="!apiTokens.length" class="muted">还没有 API 令牌。</p>
      <ul v-else class="api-token-list">
        <li v-for="token in apiTokens" :key="token.id" class="api-token-row">
          <div>
            <strong>{{ token.label }}</strong>
            <span class="session-meta">创建于 {{ timeAgo(token.createdAt) }} · 到期 {{ new Date(token.expiresAt).toLocaleDateString('zh-CN') }}</span>
          </div>
          <button class="btn btn-ghost btn-sm" type="button" @click="revokeApiToken(token)">吊销</button>
        </li>
      </ul>
    </section>

    <section class="login-records">
      <header>
        <h3>最近登录与安全动作</h3>
        <p>只记录你自己的登录、注册、改密与绑定邮箱，保留最近的 12 条。</p>
      </header>
      <p v-if="!loginRecords.length" class="muted">还没有记录。</p>
      <ul v-else>
        <li v-for="record in loginRecords" :key="record.id">
          <span class="login-record-action">{{ record.action }}</span>
          <span class="login-record-detail">{{ record.detail || '—' }}</span>
          <span class="login-record-ip">{{ record.ip || '—' }}</span>
          <time :title="dateTimeShort(record.createdAt)">{{ timeAgo(record.createdAt) }}</time>
        </li>
      </ul>
    </section>
  </div>
</template>
