<script setup>
import { onMounted, reactive, ref } from 'vue'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import { mergeSite } from '../../stores/site'
import { useGuardedAsync } from '../../composables/useRequest'

const emit = defineEmits(['loaded'])

const { run: guardedRun } = useGuardedAsync()

const loading = ref(true)
// loadFailed：GET /admin/settings 失败时表单是空壳，此时保存会把空的 about 字段
// 整体提交、把库里的问答/里程碑/此刻在做清空且不可恢复。失败就禁用保存（兜底），
// 详见 saveSettings 里"未加载成功的字段不进载荷"。
const loadFailed = ref(false)
// settingsLoaded：本表单是否真的拿到过服务端回显。只有它为真时 about 六字段才进 PUT。
const settingsLoaded = ref(false)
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

// 关于我（强化）：与后端 AdminSettingsUpdate 的六个指针字段一一对应。
// intro/status 是长文本与状态行，三个列表各自独立增删，nowUpdated 是 /now 的日期标注。
const aboutForm = reactive({
  intro: '',
  status: '',
  qa: [],
  milestones: [],
  now: [],
  nowUpdated: ''
})

// 与 server/handlers/identity.go 的 about*Limit 保持同口径：前端只做提示与禁用，
// 真正拦截在服务端（超限返回 400，文案与这里的 hint 一致）。
const QA_LIMIT = 8
const MILESTONE_LIMIT = 12
const NOW_LIMIT = 5

function emptyQA() {
  return { question: '', answer: '', link: '' }
}

function emptyMilestone() {
  return { at: '', title: '', note: '' }
}

// applySettings 把服务端回显写进表单。列表逐项深拷贝：表单直接改数组元素，
// 若绑到接口返回的对象或 site store 上，未保存的编辑会提前泄漏到前台页面。
function applySettings(setting) {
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

function addQA() {
  if (aboutForm.qa.length >= QA_LIMIT) return
  aboutForm.qa.push(emptyQA())
}

function removeQA(index) {
  aboutForm.qa.splice(index, 1)
}

function addMilestone() {
  if (aboutForm.milestones.length >= MILESTONE_LIMIT) return
  aboutForm.milestones.push(emptyMilestone())
}

function removeMilestone(index) {
  aboutForm.milestones.splice(index, 1)
}

function addNow() {
  if (aboutForm.now.length >= NOW_LIMIT) return
  aboutForm.now.push('')
}

function removeNow(index) {
  aboutForm.now.splice(index, 1)
}

// 提交前只做裁剪，不丢空行：服务端会把整行空白的条目过滤掉（先滤后数条数），
// 所以作者点"添加"后又留空的那些行不会触发"最多 8 条"。
// 表单没加载成功时返回空对象：about 六字段在服务端是指针语义（nil=不改），
// 不提交就等于"这次不动它们"，避免空壳表单把库里已有内容洗成空。
function aboutPayload() {
  if (!settingsLoaded.value) return {}
  return {
    ownerIntro: aboutForm.intro.trim(),
    ownerStatus: aboutForm.status.trim(),
    aboutQA: aboutForm.qa.map((item) => ({
      question: item.question.trim(),
      answer: item.answer.trim(),
      link: item.link.trim()
    })),
    aboutMilestones: aboutForm.milestones.map((item) => ({
      at: item.at.trim(),
      title: item.title.trim(),
      note: item.note.trim()
    })),
    aboutNow: aboutForm.now.map((item) => item.trim()),
    nowUpdated: aboutForm.nowUpdated.trim()
  }
}

async function loadSettings() {
  const { stale, value, error } = await guardedRun(({ signal }) => api.get('/admin/settings', undefined, { signal }))
  if (stale) return
  if (error) {
    loadFailed.value = true
    toastError(error)
  } else {
    applySettings(value.settings || {})
    settingsLoaded.value = true
  }
  loading.value = false
  emit('loaded')
}

async function saveSettings() {
  // 兜底：加载失败时表单没拿到服务端基线，任何保存都可能覆盖掉看不见的字段。
  if (loadFailed.value) {
    toast('设置加载失败，请刷新后重试')
    return
  }
  const name = settingsForm.siteName.trim()
  if (!name) {
    toast('站点名称不能为空')
    return
  }
  savingSettings.value = true
  try {
    // 关于我字段与站主身份并入同一次 PUT：后端整表单一次校验、一次落库，
    // 分开提交会出现"名称已改、关于我没改"的半保存状态。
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
      policeBeian: settingsForm.policeBeian.trim(),
      ...aboutPayload()
    })
    if (data.site) mergeSite(data.site)
    // 用服务端回显回填：整行留空的问答/里程碑会被后端丢掉，链接与日期也会被清洗，
    // 不回填的话界面还挂着"已保存但服务端没有"的行。
    if (data.settings) applySettings(data.settings)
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
    <template v-else>
      <p v-if="loadFailed" class="form-error">设置加载失败，请刷新后重试。为避免把已有设置覆盖成空，保存已暂时禁用。</p>
      <form class="settings-form" @submit.prevent="saveSettings">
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

      <h3>关于我（强化）</h3>
      <p class="hint">上面那段是首页身份行的一句话；下面这些只出现在「关于」页，留空的段落前台会自动跳过。</p>

      <div class="field">
        <label for="setting-about-intro">长介绍 <span class="hint">最多 3000 字</span></label>
        <textarea
          id="setting-about-intro"
          v-model="aboutForm.intro"
          rows="10"
          maxlength="3000"
          placeholder="讲讲你在做什么、怎么走到这一步的。段落之间空一行即可分段。"
        ></textarea>
        <span class="hint">空行分段（敲两下回车），每段会渲染成一个独立段落。{{ aboutForm.intro.length }} / 3000</span>
      </div>

      <div class="field">
        <label for="setting-about-status">状态行 <span class="hint">一句话 · 最多 200 字</span></label>
        <input
          id="setting-about-status"
          v-model="aboutForm.status"
          maxlength="200"
          placeholder="例如：在做一个自托管的写作台，顺手重写它的检索。"
        />
        <span class="hint">{{ aboutForm.status.length }} / 200</span>
      </div>

      <div class="settings-switches">
        <div class="field">
          <h3 class="field-caption">关于页问答 <span class="hint">最多 {{ QA_LIMIT }} 条 · 当前 {{ aboutForm.qa.length }} 条</span></h3>
          <p class="hint">回答里可以点进去的落点只接受站内路径（以 / 开头），外链与 // 开头的地址保存时会被清空。</p>

          <div class="settings-switches">
            <div v-for="(item, index) in aboutForm.qa" :key="`about-qa-${index}`" class="field">
              <div class="form-row">
                <div class="field">
                  <label :for="`about-qa-question-${index}`">问题 {{ index + 1 }} <span class="hint">最多 80 字</span></label>
                  <input :id="`about-qa-question-${index}`" v-model="item.question" maxlength="80" placeholder="例如：你平时怎么安排一天？" />
                </div>
                <div class="field">
                  <label :for="`about-qa-link-${index}`">链接 <span class="hint">可选 · 站内路径 · 最多 200 字</span></label>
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
          </div>

          <div class="form-actions">
            <button class="btn btn-ghost btn-sm" type="button" :disabled="aboutForm.qa.length >= QA_LIMIT" @click="addQA">
              添加问答
            </button>
          </div>
          <p class="hint">删光所有问答再保存就是清空（提交空数组），前台问答区整段隐藏。清空后不会自动恢复草稿：那批初始文案只在首次初始化时写一次。整行留空（问题、回答、链接都空）的条目保存后会被丢弃，届时可以再添加。</p>
        </div>

        <div class="field">
          <h3 class="field-caption">里程碑 <span class="hint">最多 {{ MILESTONE_LIMIT }} 条 · 当前 {{ aboutForm.milestones.length }} 条</span></h3>
          <p class="hint">人工填写的时间线节点，和「站点上线」「第一篇文章」这些自动节点并排显示。时间只当文字用，写 2021 或 2026-12 都可以。</p>

          <div class="settings-switches">
            <div v-for="(item, index) in aboutForm.milestones" :key="`about-milestone-${index}`" class="field">
              <div class="form-row">
                <div class="field">
                  <label :for="`about-milestone-at-${index}`">时间 {{ index + 1 }} <span class="hint">最多 16 字</span></label>
                  <input :id="`about-milestone-at-${index}`" v-model="item.at" maxlength="16" placeholder="2021 或 2026-12" />
                </div>
                <div class="field">
                  <label :for="`about-milestone-title-${index}`">标题 <span class="hint">最多 40 字</span></label>
                  <input :id="`about-milestone-title-${index}`" v-model="item.title" maxlength="40" placeholder="例如：开始写公开笔记" />
                </div>
              </div>
              <div class="field">
                <label :for="`about-milestone-note-${index}`">说明 <span class="hint">最多 160 字</span></label>
                <input :id="`about-milestone-note-${index}`" v-model="item.note" maxlength="160" placeholder="一条时间线上一句话，可留空。" />
              </div>
              <div class="form-actions">
                <button class="text-link danger" type="button" @click="removeMilestone(index)">删除第 {{ index + 1 }} 条</button>
              </div>
            </div>
          </div>

          <div class="form-actions">
            <button
              class="btn btn-ghost btn-sm"
              type="button"
              :disabled="aboutForm.milestones.length >= MILESTONE_LIMIT"
              @click="addMilestone"
            >
              添加里程碑
            </button>
          </div>
          <p class="hint">整行留空（时间、标题、说明都空）的条目保存后会被丢弃，届时可以再添加。</p>
        </div>

        <div class="field">
          <h3 class="field-caption">「此刻在做」 <span class="hint">最多 {{ NOW_LIMIT }} 条 · 当前 {{ aboutForm.now.length }} 条</span></h3>
          <p class="hint">一张 /now 小卡：最近在折腾什么。每行一条，空行保存时会被丢掉。</p>

          <div class="settings-switches">
            <div v-for="(item, index) in aboutForm.now" :key="`about-now-${index}`" class="field">
              <label :for="`about-now-item-${index}`">第 {{ index + 1 }} 条 <span class="hint">最多 80 字</span></label>
              <input :id="`about-now-item-${index}`" v-model="aboutForm.now[index]" maxlength="80" placeholder="例如：把搜索从关键词换成向量检索。" />
              <div class="form-actions">
                <button class="text-link danger" type="button" @click="removeNow(index)">删除第 {{ index + 1 }} 条</button>
              </div>
            </div>
          </div>

          <div class="form-actions">
            <button class="btn btn-ghost btn-sm" type="button" :disabled="aboutForm.now.length >= NOW_LIMIT" @click="addNow">
              添加一条
            </button>
          </div>
        </div>

        <div class="field">
          <label for="setting-about-now-updated">「此刻在做」更新日期 <span class="hint">可选</span></label>
          <input id="setting-about-now-updated" v-model="aboutForm.nowUpdated" type="date" />
          <span class="hint">显示成「更新于 2026-12-04」。日期不成立（例如 2026-02-30）保存时会被清空，不会卡住整张表单。</span>
        </div>
      </div>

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
        <button class="btn btn-primary btn-sm" type="submit" :disabled="savingSettings || loadFailed">
          {{ savingSettings ? '保存中…' : '保存设置' }}
        </button>
      </div>
    </form>
    </template>
  </div>
</template>
