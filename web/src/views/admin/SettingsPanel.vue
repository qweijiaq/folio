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
const aboutForm = reactive({
  intro: '',
  status: '',
  qa: [],
  milestones: [],
  now: [],
  nowUpdated: ''
})

const QA_LIMIT = 8
const MILESTONE_LIMIT = 12
const NOW_LIMIT = 5

// 每张卡的保存状态：'idle' | 'saving' | 'saved' | 'error'
const cardState = reactive({
  site: { status: 'idle', message: '' },
  owner: { status: 'idle', message: '' },
  about: { status: 'idle', message: '' },
  login: { status: 'idle', message: '' }
})

function emptyQA() {
  return { question: '', answer: '', link: '' }
}
function emptyMilestone() {
  return { at: '', title: '', note: '' }
}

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
  if (card === 'about') {
    return {
      ownerIntro: aboutForm.intro,
      ownerStatus: aboutForm.status,
      aboutQA: aboutForm.qa.map((item) => ({ ...item })),
      aboutMilestones: aboutForm.milestones.map((item) => ({ ...item })),
      aboutNow: aboutForm.now.slice(),
      nowUpdated: aboutForm.nowUpdated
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
  () => isDirty('site') || isDirty('owner') || isDirty('about') || isDirty('login')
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

  aboutForm.intro = setting.ownerIntro || ''
  aboutForm.status = setting.ownerStatus || ''
  aboutForm.qa = (setting.aboutQA || []).map((item) => ({
    question: item.question || '',
    answer: item.answer || '',
    link: item.link || ''
  }))
  aboutForm.milestones = (setting.aboutMilestones || []).map((item) => ({
    at: item.at || '',
    title: item.title || '',
    note: item.note || ''
  }))
  aboutForm.now = (setting.aboutNow || []).map((item) => String(item || ''))
  aboutForm.nowUpdated = setting.nowUpdated || ''
}

// 重设基线：保存成功后与服务端回显对齐，脏标记自然清零。
function resetBaseline(data) {
  if (data?.settings) applySettings(data.settings)
  for (const card of ['site', 'owner', 'about', 'login']) {
    baseline[card] = cardPayload(card)
  }
  if (data?.site) mergeSite(data.site)
}

function addQA() {
  if (aboutForm.qa.length < QA_LIMIT) aboutForm.qa.push(emptyQA())
}
function removeQA(index) {
  aboutForm.qa.splice(index, 1)
}
function addMilestone() {
  if (aboutForm.milestones.length < MILESTONE_LIMIT) aboutForm.milestones.push(emptyMilestone())
}
function removeMilestone(index) {
  aboutForm.milestones.splice(index, 1)
}
function addNow() {
  if (aboutForm.now.length < NOW_LIMIT) aboutForm.now.push('')
}
function removeNow(index) {
  aboutForm.now.splice(index, 1)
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
  } else if (card === 'about') {
    aboutForm.intro = setting.ownerIntro || ''
    aboutForm.status = setting.ownerStatus || ''
    aboutForm.qa = (setting.aboutQA || []).map((item) => ({
      question: item.question || '',
      answer: item.answer || '',
      link: item.link || ''
    }))
    aboutForm.milestones = (setting.aboutMilestones || []).map((item) => ({
      at: item.at || '',
      title: item.title || '',
      note: item.note || ''
    }))
    aboutForm.now = (setting.aboutNow || []).map((item) => String(item || ''))
    aboutForm.nowUpdated = setting.nowUpdated || ''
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
      <section class="settings-card">
        <header class="settings-card-head">
          <div>
            <h3>关于页强化</h3>
            <p class="hint">长介绍、状态行、问答、里程碑与「此刻在做」，只出现在「关于」页。</p>
          </div>
          <span class="settings-card-status" :data-state="cardState.about.status">{{ statusText('about') }}</span>
        </header>

        <div class="field">
          <label for="setting-about-intro">长介绍 <span class="hint">最多 3000 字</span></label>
          <textarea
            id="setting-about-intro"
            v-model="aboutForm.intro"
            rows="8"
            maxlength="3000"
            placeholder="讲讲你在做什么、怎么走到这一步的。段落之间空一行即可分段。"
          ></textarea>
          <span class="hint">空行分段（敲两下回车）。{{ aboutForm.intro.length }} / 3000</span>
        </div>

        <div class="field">
          <label for="setting-about-status">状态行 <span class="hint">一句话 · 最多 200 字</span></label>
          <input id="setting-about-status" v-model="aboutForm.status" maxlength="200" placeholder="例如：在做一个自托管的写作台，顺手重写它的检索。" />
          <span class="hint">{{ aboutForm.status.length }} / 200</span>
        </div>

        <div class="field">
          <h3 class="field-caption">关于页问答 <span class="hint">最多 {{ QA_LIMIT }} 条 · 当前 {{ aboutForm.qa.length }} 条</span></h3>
          <p class="hint">回答里可点的落点只接受站内路径（以 / 开头），外链与 // 开头保存时会被清空。</p>
          <div v-for="(item, index) in aboutForm.qa" :key="`about-qa-${index}`" class="field settings-subcard">
            <div class="form-row">
              <div class="field">
                <label :for="`about-qa-question-${index}`">问题 {{ index + 1 }} <span class="hint">最多 80 字</span></label>
                <input :id="`about-qa-question-${index}`" v-model="item.question" maxlength="80" placeholder="例如：你平时怎么安排一天？" />
              </div>
              <div class="field">
                <label :for="`about-qa-link-${index}`">链接 <span class="hint">可选 · 站内路径</span></label>
                <input :id="`about-qa-link-${index}`" v-model="item.link" maxlength="200" placeholder="/projects" />
              </div>
            </div>
            <div class="field">
              <label :for="`about-qa-answer-${index}`">回答 <span class="hint">最多 400 字</span></label>
              <textarea :id="`about-qa-answer-${index}`" v-model="item.answer" rows="3" maxlength="400"></textarea>
            </div>
            <div class="form-actions">
              <button class="text-link danger" type="button" @click="removeQA(index)">删除第 {{ index + 1 }} 条</button>
            </div>
          </div>
          <div class="form-actions">
            <button class="btn btn-ghost btn-sm" type="button" :disabled="aboutForm.qa.length >= QA_LIMIT" @click="addQA">添加问答</button>
          </div>
        </div>

        <div class="field">
          <h3 class="field-caption">里程碑 <span class="hint">最多 {{ MILESTONE_LIMIT }} 条 · 当前 {{ aboutForm.milestones.length }} 条</span></h3>
          <p class="hint">人工填写的时间线节点，和「站点上线」这些自动节点并排显示。时间只当文字用。</p>
          <div v-for="(item, index) in aboutForm.milestones" :key="`about-milestone-${index}`" class="field settings-subcard">
            <div class="form-row">
              <div class="field">
                <label :for="`about-milestone-at-${index}`">时间 <span class="hint">最多 16 字</span></label>
                <input :id="`about-milestone-at-${index}`" v-model="item.at" maxlength="16" placeholder="2021 或 2026-12" />
              </div>
              <div class="field">
                <label :for="`about-milestone-title-${index}`">标题 <span class="hint">最多 40 字</span></label>
                <input :id="`about-milestone-title-${index}`" v-model="item.title" maxlength="40" placeholder="例如：开始写公开笔记" />
              </div>
            </div>
            <div class="field">
              <label :for="`about-milestone-note-${index}`">说明 <span class="hint">最多 160 字</span></label>
              <input :id="`about-milestone-note-${index}`" v-model="item.note" maxlength="160" placeholder="一句话，可留空。" />
            </div>
            <div class="form-actions">
              <button class="text-link danger" type="button" @click="removeMilestone(index)">删除第 {{ index + 1 }} 条</button>
            </div>
          </div>
          <div class="form-actions">
            <button class="btn btn-ghost btn-sm" type="button" :disabled="aboutForm.milestones.length >= MILESTONE_LIMIT" @click="addMilestone">添加里程碑</button>
          </div>
        </div>

        <div class="field">
          <h3 class="field-caption">「此刻在做」 <span class="hint">最多 {{ NOW_LIMIT }} 条 · 当前 {{ aboutForm.now.length }} 条</span></h3>
          <p class="hint">一张 /now 小卡：最近在折腾什么。空行保存时会被丢掉。</p>
          <div v-for="(item, index) in aboutForm.now" :key="`about-now-${index}`" class="field settings-subcard">
            <label :for="`about-now-item-${index}`">第 {{ index + 1 }} 条 <span class="hint">最多 80 字</span></label>
            <input :id="`about-now-item-${index}`" v-model="aboutForm.now[index]" maxlength="80" placeholder="例如：把搜索从关键词换成向量检索。" />
            <div class="form-actions">
              <button class="text-link danger" type="button" @click="removeNow(index)">删除第 {{ index + 1 }} 条</button>
            </div>
          </div>
          <div class="form-actions">
            <button class="btn btn-ghost btn-sm" type="button" :disabled="aboutForm.now.length >= NOW_LIMIT" @click="addNow">添加一条</button>
          </div>
        </div>

        <div class="field">
          <label for="setting-about-now-updated">「此刻在做」更新日期 <span class="hint">可选</span></label>
          <input id="setting-about-now-updated" v-model="aboutForm.nowUpdated" type="date" />
          <span class="hint">显示成「更新于 2026-12-04」。日期不成立保存时会被清空，不会卡住整张卡。</span>
        </div>

        <div class="settings-card-actions">
          <button class="btn btn-primary btn-sm" type="button" :disabled="cardState.about.status === 'saving' || loadFailed" @click="saveCard('about')">
            保存关于页
          </button>
        </div>
      </section>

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
