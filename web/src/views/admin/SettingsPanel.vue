<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import { mergeSite } from '../../stores/site'
import SelectBox from '../../components/SelectBox.vue'


// 站点信息和首页链接分别保存，登录开关统一在用户管理的注册设置中维护。
const emit = defineEmits(['loaded'])

const loading = ref(true)
const loadFailed = ref(false)
// 远端基线：用于判断每张卡是否有未保存修改（不做深比较，按卡片快照）。
const baseline = reactive({})
const settingsForm = reactive({
  homeLeadID: 0,
  siteName: '',
  siteDesc: '',
  siteOwner: '',
  ownerGithub: '',
  icpBeian: '',
  policeBeian: ''
})
// 每张卡的保存状态：'idle' | 'saving' | 'saved' | 'error'
const cardState = reactive({
  site: { status: 'idle', message: '' },
  owner: { status: 'idle', message: '' },
})

// snapshot 生成卡片当前值，用于脏检测与「是否改过」判断。
function cardPayload(card) {
  if (card === 'site') {
    return {
      homeLeadID: settingsForm.homeLeadID,
      siteName: settingsForm.siteName.trim(),
      siteDesc: settingsForm.siteDesc.trim(),
      siteOwner: settingsForm.siteOwner.trim(),
      icpBeian: settingsForm.icpBeian.trim(),
      policeBeian: settingsForm.policeBeian.trim()
    }
  }
  if (card === 'owner') {
    return {
      ownerGithub: settingsForm.ownerGithub.trim()
    }
  }
}

// 脏检测：逐卡与基线快照比较（JSON 比较足够，字段都是标量/小数组）。
function isDirty(card) {
  if (!baseline[card]) return false
  return JSON.stringify(cardPayload(card)) !== JSON.stringify(baseline[card])
}
const anyDirty = computed(
  () => isDirty('site') || isDirty('owner')
)

// applySettings 将服务端设置填入表单。
function applySettings(setting) {
  settingsForm.homeLeadID = setting.homeLeadID || 0
  settingsForm.siteName = setting.siteName || ''
  settingsForm.siteDesc = setting.siteDesc || ''
  settingsForm.siteOwner = setting.siteOwner || ''
  settingsForm.ownerGithub = setting.ownerGithub || ''
  settingsForm.icpBeian = setting.icpBeian || ''
  settingsForm.policeBeian = setting.policeBeian || ''
}

// 重设基线：保存成功后与服务端回显对齐，脏标记自然清零。
function resetBaseline(data) {
  if (data?.settings) applySettings(data.settings)
  for (const card of ['site', 'owner']) {
    baseline[card] = cardPayload(card)
  }
  if (data?.site) mergeSite(data.site)
}

const leadArticles = ref([])
const leadOptions = computed(() => {
  const options = [{ value: 0, label: '自动跟随文章列表' }, ...leadArticles.value]
  const id = settingsForm.homeLeadID
  if (id && !leadArticles.value.some(item => item.value === id)) {
    options.push({ value: id, label: '原头条已下线，当前自动显示', disabled: true })
  }
  return options
})

let loadController = null
// loadSettings 加载站点设置。
async function loadSettings() {
  loading.value = true
  loadFailed.value = false
  loadController?.abort()
  loadController = new AbortController()
  try {
    const data = await api.get('/admin/settings', undefined, { signal: loadController.signal })
    leadArticles.value = data.leadArticles || []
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
    settingsForm.homeLeadID = setting.homeLeadID || 0
    settingsForm.siteName = setting.siteName || ''
    settingsForm.siteDesc = setting.siteDesc || ''
    settingsForm.siteOwner = setting.siteOwner || ''
    settingsForm.icpBeian = setting.icpBeian || ''
    settingsForm.policeBeian = setting.policeBeian || ''
  } else if (card === 'owner') {
    settingsForm.ownerGithub = setting.ownerGithub || ''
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

// statusText 返回功能启用状态的展示文案。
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
        <div class="field">
          <label for="setting-home-lead">首页头条</label>
          <SelectBox id="setting-home-lead" v-model="settingsForm.homeLeadID" :options="leadOptions"
            aria-label="首页头条" :disabled="loadFailed || cardState.site.status === 'saving'" />
          <p class="hint">固定后，置顶其他文章不会替换头条。头条下线时自动显示列表首篇。</p>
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

      <section class="settings-card">
        <header class="settings-card-head">
          <div>
            <h3>首页链接</h3>
            <p class="hint">设置首页的 GitHub 链接。</p>
          </div>
          <span class="settings-card-status" :data-state="cardState.owner.status">{{ statusText('owner') }}</span>
        </header>
        <div class="field">
          <label for="setting-owner-github">GitHub <span class="hint">可选</span></label>
          <input id="setting-owner-github" v-model="settingsForm.ownerGithub" maxlength="200" placeholder="https://github.com/…" />
        </div>
        <p class="hint">链接只接受 http:// 或 https:// 开头，其他协议保存时会自动清空。</p>
        <div class="settings-card-actions">
          <button class="btn btn-primary btn-sm" type="button" :disabled="cardState.owner.status === 'saving' || loadFailed" @click="saveCard('owner')">
            保存首页链接
          </button>
        </div>
      </section>

    </template>
  </div>
</template>
