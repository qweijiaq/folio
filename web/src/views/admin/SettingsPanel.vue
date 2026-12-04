<script setup>
import { onMounted, reactive, ref } from 'vue'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import { mergeSite } from '../../stores/site'
import { useGuardedAsync } from '../../composables/useRequest'

const emit = defineEmits(['loaded'])

const { run: guardedRun } = useGuardedAsync()

const loading = ref(true)
const savingSettings = ref(false)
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

async function loadSettings() {
  const { stale, value, error } = await guardedRun(({ signal }) => api.get('/admin/settings', undefined, { signal }))
  if (stale) return
  if (error) {
    toastError(error)
  } else {
    const setting = value.settings || {}
    settingsForm.siteName = setting.siteName || ''
    settingsForm.siteDesc = setting.siteDesc || ''
    settingsForm.siteOwner = setting.siteOwner || ''
    settingsForm.ownerBio = setting.ownerBio || ''
    settingsForm.ownerGithub = setting.ownerGithub || ''
    settingsForm.ownerEmail = setting.ownerEmail || ''
    settingsForm.ownerTwitter = setting.ownerTwitter || ''
    settingsForm.ownerSince = setting.ownerSince || ''
    settingsForm.loginCaptcha = Boolean(setting.loginCaptcha)
    settingsForm.icpBeian = setting.icpBeian || ''
    settingsForm.policeBeian = setting.policeBeian || ''
  }
  loading.value = false
  emit('loaded')
}

async function saveSettings() {
  const name = settingsForm.siteName.trim()
  if (!name) {
    toast('站点名称不能为空')
    return
  }
  savingSettings.value = true
  try {
    const data = await api.put('/admin/settings', {
      siteName: name,
      siteDesc: settingsForm.siteDesc.trim(),
      siteOwner: settingsForm.siteOwner.trim(),
      ownerBio: settingsForm.ownerBio.trim(),
      ownerGithub: settingsForm.ownerGithub.trim(),
      ownerEmail: settingsForm.ownerEmail.trim(),
      ownerTwitter: settingsForm.ownerTwitter.trim(),
      ownerSince: Number(settingsForm.ownerSince) || 0,
      loginCaptcha: settingsForm.loginCaptcha,
      icpBeian: settingsForm.icpBeian.trim(),
      policeBeian: settingsForm.policeBeian.trim()
    })
    if (data.site) mergeSite(data.site)
    toast('站点设置已保存')
  } catch (err) {
    toastError(err)
  } finally {
    savingSettings.value = false
  }
}

onMounted(loadSettings)
</script>

<template>
  <div class="panel">
    <header class="panel-head">
      <h2>站点设置</h2>
      <p>站点名称、描述与维护者会立即显示在页头、页脚和首页。公开注册与 QQ 登录开关在「注册与邀请」里。</p>
    </header>

    <p v-if="loading" class="muted loading-line">正在加载…</p>
    <form v-else class="settings-form" @submit.prevent="saveSettings">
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

      <div class="form-row">
        <div class="field">
          <label for="setting-icp">ICP 备案号 <span class="hint">可选</span></label>
          <input id="setting-icp" v-model="settingsForm.icpBeian" maxlength="64" placeholder="例如：浙ICP备2026xxxxxx号-1" />
        </div>
        <div class="field">
          <label for="setting-police">公安备案号 <span class="hint">可选</span></label>
          <input id="setting-police" v-model="settingsForm.policeBeian" maxlength="64" placeholder="例如：浙公网安备 3301xxxxxxxx号" />
        </div>
      </div>
      <p class="hint">填写后页脚会显示对应备案号，ICP 备案号会链接到工信部备案查询页；留空则不显示。</p>

      <h3>关于我</h3>
      <p class="hint">这些内容出现在首页身份行与「关于」页：写你正在做的事，比写头衔更有用。</p>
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

      <div class="settings-switches">
        <label class="switch-row">
          <input v-model="settingsForm.loginCaptcha" type="checkbox" />
          <span>
            <strong>登录图形验证码</strong>
            <small>开启后密码登录和发送邮箱验证码都需要输入图片字符。环境变量只作为首次启动的默认值。</small>
          </span>
        </label>
      </div>

      <div class="form-actions">
        <button class="btn btn-primary btn-sm" type="submit" :disabled="savingSettings">
          {{ savingSettings ? '保存中…' : '保存设置' }}
        </button>
      </div>
    </form>
  </div>
</template>
