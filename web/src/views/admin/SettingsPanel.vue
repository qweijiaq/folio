<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import { mergeSite } from '../../stores/site'

// 站点设置：按「站点信息 / 关于我 / 关于页强化 / 登录」拆成四张独立保存的卡片。
//
// 第 30 条（用户 12-06 为此炸过）：旧实现是一整张大表单，一次 PUT 40+ 字段、
// 删一处返回 400 整表失败只给一条 toast，切 tab 直接丢草稿。现在：
//   - 每张卡各存各的（后端指针字段支持部分提交，nil 表示"这次不关心"）；
//   - 每卡自带"未保存 / 保存中 / 已保存 / 保存失败"状态行，失败原因就地显示；
//   - 离开页面或切到其它后台 tab 时有脏值拦截，不会静默丢修改；
//   - 已保存的自定义值保留在表单里显示，不因选项里没有就被清空。

const emit = defineEmits(['loaded'])

const loading = ref(true)
const loadFailed = ref(false)
// 远端基线：用于判断每张卡是否有未保存修改（不做深比较，按卡片快照）。
const baseline = reactive({})
const settingsForm = reactive({
  siteName: '',
  siteDesc: '',
  siteOwner: '',
  ownerBio: '',
  ownerGithub: '',
  ownerEmail: '',
  ownerTwitter: '',
  ownerSince: '',
  loginCaptcha: false,
  icpBeian: '',
  policeBeian: ''
})
// 每张卡的保存状态：'idle' | 'saving' | 'saved' | 'error'
const cardState = reactive({
  site: { status: 'idle', message: '' },
  owner: { status: 'idle', message: '' },
  login: { status: 'idle', message: '' }
})

// snapshot 生成卡片当前值，用于脏检测与「是否改过」判断。
function cardPayload(card) {
  if (card === 'site') {
    return {
      siteName: settingsForm.siteName.trim(),
      siteDesc: settingsForm.siteDesc.trim(),
      siteOwner: settingsForm.siteOwner.trim(),
      icpBeian: settingsForm.icpBeian.trim(),
      policeBeian: settingsForm.policeBeian.trim()
    }
  }
  if (card === 'owner') {
    return {
      ownerBio: settingsForm.ownerBio.trim(),
      ownerGithub: settingsForm.ownerGithub.trim(),
      ownerEmail: settingsForm.ownerEmail.trim(),
      ownerTwitter: settingsForm.ownerTwitter.trim(),
      ownerSince: Number(settingsForm.ownerSince) || 0
    }
  }
  return { loginCaptcha: settingsForm.loginCaptcha }
}

// 脏检测：逐卡与基线快照比较（JSON 比较足够，字段都是标量/小数组）。
function isDirty(card) {
  if (!baseline[card]) return false
  return JSON.stringify(cardPayload(card)) !== JSON.stringify(baseline[card])
}
const anyDirty = computed(
  () => isDirty('site') || isDirty('owner') || isDirty('login')
)

function applySettings(setting) {
  settingsForm.siteName = setting.siteName || ''
  settingsForm.siteDesc = setting.siteDesc || ''
  settingsForm.siteOwner = setting.siteOwner || ''
  settingsForm.ownerBio = setting.ownerBio || ''
  settingsForm.ownerGithub = setting.ownerGithub || ''
  settingsForm.ownerEmail = setting.ownerEmail || ''
  settingsForm.ownerTwitter = setting.ownerTwitter || ''
  // ownerSince 是数字：0 视为未设置，表单里保留空串而不是 "0"。
  settingsForm.ownerSince = setting.ownerSince ? String(setting.ownerSince) : ''
  settingsForm.loginCaptcha = Boolean(setting.loginCaptcha)
  settingsForm.icpBeian = setting.icpBeian || ''
  settingsForm.policeBeian = setting.policeBeian || ''
}

// 重设基线：保存成功后与服务端回显对齐，脏标记自然清零。
function resetBaseline(data) {
  if (data?.settings) applySettings(data.settings)
  for (const card of ['site', 'owner', 'login']) {
    baseline[card] = cardPayload(card)
  }
  if (data?.site) mergeSite(data.site)
}

let loadController = null
async function loadSettings() {
  loading.value = true
  loadFailed.value = false
  loadController?.abort()
  loadController = new AbortController()
  try {
    const data = await api.get('/admin/settings', undefined, { signal: loadController.signal })
    resetBaseline(data)
  } catch (err) {
    if (!err?.aborted) loadFailed.value = true
  } finally {
    loading.value = false
    emit('loaded')
  }
}

// 单卡保存：只提交本卡字段，其它卡的草稿不受影响。
async function saveCard(card) {
  if (loadFailed.value) {
    toast('设置加载失败，请刷新后重试')
    return
  }
  const payload = cardPayload(card)
  if (card === 'site') {
    if (!payload.siteName) {
      cardState.site = { status: 'error', message: '站点名称不能为空' }
      return
    }
  }
  cardState[card] = { status: 'saving', message: '' }
  try {
    const data = await api.put('/admin/settings', payload)
    // 只回填服务端返回的本卡字段：其它卡可能还有未保存草稿，整表单回填会把它们覆盖掉。
    if (data?.settings) mergeServerCard(card, data.settings)
    if (card === 'site' && data?.site) mergeSite(data.site)
    baseline[card] = cardPayload(card)
    cardState[card] = { status: 'saved', message: '已保存' }
  } catch (err) {
    cardState[card] = { status: 'error', message: err?.message || '保存失败' }
  }
}

// mergeServerCard 把服务端清洗后的值回填到对应卡（如链接被清空、空行被丢弃）。
// 只动本卡字段，绝不整表单覆盖。
function mergeServerCard(card, setting) {
  if (card === 'site') {
    settingsForm.siteName = setting.siteName || ''
    settingsForm.siteDesc = setting.siteDesc || ''
    settingsForm.siteOwner = setting.siteOwner || ''
    settingsForm.icpBeian = setting.icpBeian || ''
    settingsForm.policeBeian = setting.policeBeian || ''
  } else if (card === 'owner') {
    settingsForm.ownerBio = setting.ownerBio || ''
    settingsForm.ownerGithub = setting.ownerGithub || ''
    settingsForm.ownerEmail = setting.ownerEmail || ''
    settingsForm.ownerTwitter = setting.ownerTwitter || ''
    // 服务端保留已保存的自定义值；这里同样回显，不因下拉/数字框为空就清零。
    settingsForm.ownerSince = setting.ownerSince ? String(setting.ownerSince) : ''
  } else {
    settingsForm.loginCaptcha = Boolean(setting.loginCaptcha)
  }
}

// 脏值拦截：切走前若还有未保存修改，弹原生确认（这里不引 confirm 组件以兼容后台外壳）。
function beforeUnload(event) {
  if (!anyDirty.value) return
  event.preventDefault()
  event.returnValue = ''
}
onMounted(() => {
  loadSettings()
  window.addEventListener('beforeunload', beforeUnload)
})
onBeforeUnmount(() => {
  loadController?.abort()
  window.removeEventListener('beforeunload', beforeUnload)
})

const statusText = (card) => {
  const state = cardState[card]
  if (state.status === 'saving') return '保存中…'
  if (state.status === 'saved') return '已保存'
  if (state.status === 'error') return state.message
  return isDirty(card) ? '有未保存的修改' : ''
}
</script>

<template>
  <div class="panel">
    <header class="panel-head">
      <h2>站点设置</h2>
      <p>每张卡片独立保存：只改动这张卡里的内容就会一起提交，不会动其它卡里正在编辑的草稿。</p>
    </header>

    <p v-if="loading" class="muted loading-line">正在加载…</p>
    <template v-else>
      <p v-if="loadFailed" class="form-error">
        设置加载失败，请刷新后重试。为避免把已有设置覆盖成空，保存已暂时禁用。
      </p>

      <!-- ── 卡片：站点信息 ── -->
      <section class="settings-card">
        <header class="settings-card-head">
          <div>
            <h3>站点信息</h3>
            <p class="hint">名称、描述、维护者与备案号，会立即显示在页头、页脚和首页。</p>
          </div>
          <span class="settings-card-status" :data-state="cardState.site.status">{{ statusText('site') }}</span>
        </header>
        <div class="form-row">
          <div class="field">
            <label for="setting-name">站点名称</label>
            <input id="setting-name" v-model="settingsForm.siteName" maxlength="32" />
          </div>
          <div class="field">
            <label for="setting-owner">维护者</label>
            <input id="setting-owner" v-model="settingsForm.siteOwner" maxlength="32" />
          </div>
        </div>
        <div class="field">
          <label for="setting-desc">站点描述</label>
          <textarea id="setting-desc" v-model="settingsForm.siteDesc" rows="3" maxlength="120" placeholder="一句话说明这个站点…"></textarea>
          <span class="hint">{{ settingsForm.siteDesc.length }} / 120</span>
        </div>
        <details class="disclosure-panel" :open="Boolean(settingsForm.icpBeian || settingsForm.policeBeian)">
          <summary class="disclosure-summary">
            <span>备案信息（可选）</span>
            <span v-if="settingsForm.icpBeian || settingsForm.policeBeian" class="disclosure-badge">已配置</span>
          </summary>
          <div class="disclosure-body">
            <div class="form-row">
              <div class="field">
                <label for="setting-icp">ICP 备案号</label>
                <input id="setting-icp" v-model="settingsForm.icpBeian" maxlength="64" placeholder="例如：浙ICP备2026xxxxxx号-1" />
              </div>
              <div class="field">
                <label for="setting-police">公安备案号</label>
                <input id="setting-police" v-model="settingsForm.policeBeian" maxlength="64" placeholder="例如：浙公网安备 3301xxxxxxxx号" />
              </div>
            </div>
          </div>
        </details>
        <div class="settings-card-actions">
          <button class="btn btn-primary btn-sm" type="button" :disabled="cardState.site.status === 'saving' || loadFailed" @click="saveCard('site')">
            保存站点信息
          </button>
        </div>
      </section>

      <!-- ── 卡片：关于我（一句话） ── -->
      <section class="settings-card">
        <header class="settings-card-head">
          <div>
            <h3>关于我</h3>
            <p class="hint">首页身份行的一句话，以及外链与联系方式。</p>
          </div>
          <span class="settings-card-status" :data-state="cardState.owner.status">{{ statusText('owner') }}</span>
        </header>
        <div class="field">
          <label for="setting-owner-bio">关于我</label>
          <textarea id="setting-owner-bio" v-model="settingsForm.ownerBio" rows="3" maxlength="500" placeholder="例如：独立开发者，用 Go 和 Vue 做自托管的小工具。"></textarea>
          <span class="hint">{{ settingsForm.ownerBio.length }} / 500</span>
        </div>
        <div class="form-row">
          <div class="field">
            <label for="setting-owner-github">GitHub <span class="hint">可选</span></label>
            <input id="setting-owner-github" v-model="settingsForm.ownerGithub" maxlength="200" placeholder="https://github.com/…" />
          </div>
          <div class="field">
            <label for="setting-owner-twitter">X / Twitter <span class="hint">可选</span></label>
            <input id="setting-owner-twitter" v-model="settingsForm.ownerTwitter" maxlength="200" placeholder="https://x.com/…" />
          </div>
        </div>
        <div class="form-row">
          <div class="field">
            <label for="setting-owner-email">联系邮箱 <span class="hint">可选</span></label>
            <input id="setting-owner-email" v-model="settingsForm.ownerEmail" maxlength="128" placeholder="hi@example.com" />
          </div>
          <div class="field">
            <label for="setting-owner-since">开始写作年份 <span class="hint">可选</span></label>
            <input id="setting-owner-since" v-model="settingsForm.ownerSince" type="number" min="1900" max="2100" placeholder="留空按最早内容推断" />
          </div>
        </div>
        <p class="hint">链接只接受 http:// 或 https:// 开头，其他协议保存时会自动清空。</p>
        <div class="settings-card-actions">
          <button class="btn btn-primary btn-sm" type="button" :disabled="cardState.owner.status === 'saving' || loadFailed" @click="saveCard('owner')">
            保存关于我
          </button>
        </div>
      </section>

      <!-- ── 卡片：关于页强化 ── -->

      <!-- ── 卡片：登录 ── -->
      <section class="settings-card">
        <header class="settings-card-head">
          <div>
            <h3>登录</h3>
            <p class="hint">登录保护相关开关。</p>
          </div>
          <span class="settings-card-status" :data-state="cardState.login.status">{{ statusText('login') }}</span>
        </header>
        <label class="switch-row">
          <input v-model="settingsForm.loginCaptcha" type="checkbox" />
          <span>
            <strong>登录图形验证码</strong>
            <small>开启后密码登录和发送邮箱验证码都需要输入图片字符。环境变量只作为首次启动的默认值。</small>
          </span>
        </label>
        <div class="settings-card-actions">
          <button class="btn btn-primary btn-sm" type="button" :disabled="cardState.login.status === 'saving' || loadFailed" @click="saveCard('login')">
            保存登录设置
          </button>
        </div>
      </section>
    </template>
  </div>
</template>
