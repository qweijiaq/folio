<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import { auth, refreshMe } from '../stores/auth'
import { toast, toastError } from '../stores/toast'
import { confirmDialog } from '../stores/confirm'
import { roleLabel } from '../utils/format'
import { useGuardedAsync } from '../composables/useRequest'
import UserAvatar from '../components/UserAvatar.vue'
import Icon from '../components/Icon.vue'
import PasswordInput from '../components/PasswordInput.vue'
import SelectBox from '../components/SelectBox.vue'
import OverviewPanel from './admin/OverviewPanel.vue'
import DashboardPanel from './admin/DashboardPanel.vue'
import ContentsPanel from './admin/ContentsPanel.vue'
import CategoriesPanel from './admin/CategoriesPanel.vue'
import SeriesPanel from './admin/SeriesPanel.vue'
import ProjectsPanel from './admin/ProjectsPanel.vue'
import WorksPanel from './admin/WorksPanel.vue'
import AiFeedbackPanel from './admin/AiFeedbackPanel.vue'
import ImagesPanel from './admin/ImagesPanel.vue'
import MediaPanel from './admin/MediaPanel.vue'
import RequestsPanel from './admin/RequestsPanel.vue'
import NoticesPanel from './admin/NoticesPanel.vue'
import ModerationPanel from './admin/ModerationPanel.vue'
import UsersPanel from './admin/UsersPanel.vue'
import AccessPanel from './admin/AccessPanel.vue'
import StoragePanel from './admin/StoragePanel.vue'
import SettingsPanel from './admin/SettingsPanel.vue'
import LogsPanel from './admin/LogsPanel.vue'
import { usePageMeta } from '../composables/usePageMeta'
import '../styles/pages/admin.css'
import '../styles/pages/me.css'
import '../styles/pages/site-misc.css'
import '../styles/pages/ask.css'

const route = useRoute()
const router = useRouter()

usePageMeta(() => ({ title: '管理后台', description: '知微管理后台', noindex: true }))

const tab = ref(String(route.query.tab || 'overview'))
const loading = ref(true)
const tabLoading = ref(false)
const stats = ref(null)
const accessRequests = ref([])
const aiSummaryForm = reactive({
  enabled: false,
  provider: 'anthropic',
  model: '',
  apiKey: ''
})
const aiSummaryInfo = reactive({
  enabled: false,
  provider: 'anthropic',
  model: '',
  hasKey: false,
  source: 'none',
  error: '',
  providers: []
})
const savingAISummary = ref(false)
const clearingAISummary = ref(false)

const isSuper = computed(() => auth.user?.role === 'super_admin')
const staff = computed(() => ['super_admin', 'admin'].includes(auth.user?.role))
// 已拆分出壳的面板：自己负责挂载即加载，壳层不再在 loadTab 里替它拉数据。
const selfLoadedTabs = new Set(['overview', 'dashboard', 'content', 'categories', 'series', 'projects', 'works', 'ai-feedback', 'images', 'media', 'requests', 'notices', 'moderation', 'users', 'access', 'storage', 'settings', 'logs'])

function onPanelLoaded() {
  loading.value = false
}

// 每个壳层 loader 一个守卫实例：它们会在 tab 切换/首屏时并发，互不应取消对方。
const statsGuard = useGuardedAsync()
const accessRequestsGuard = useGuardedAsync()
const aiSummaryGuard = useGuardedAsync()

const aiProvider = computed(() => (aiSummaryInfo.providers || []).find((item) => item.id === aiSummaryForm.provider) || null)
const aiSourceLabel = computed(() => ({
  database: '网页设置',
  env: '环境变量',
  none: '未配置'
}[aiSummaryInfo.source] || '未配置'))
const aiModelOptions = computed(() => {
  const list = aiProvider.value?.models || []
  if (aiSummaryForm.model && !list.some((item) => item.id === aiSummaryForm.model)) {
    return [...list, { id: aiSummaryForm.model, name: aiSummaryForm.model }]
  }
  return list
})
const aiProviderSelectOptions = computed(() =>
  (aiSummaryInfo.providers || []).map((provider) => ({ value: provider.id, label: provider.name }))
)
const aiModelSelectOptions = computed(() =>
  aiModelOptions.value.map((item) => ({
    value: item.id,
    label: item.note ? `${item.name}（${item.note}）` : item.name
  }))
)
const pendingAccess = computed(() => accessRequests.value.filter((item) => item.status === 'pending').length)

const tabs = computed(() => {
  const list = [
    { key: 'overview', label: '概览', icon: 'home' },
    { key: 'dashboard', label: '数据看板', icon: 'chart' },
    { key: 'content', label: '内容管理', icon: 'edit' },
    { key: 'categories', label: '分类管理', icon: 'tag' },
    { key: 'series', label: '合集管理', icon: 'layers' },
    { key: 'projects', label: '项目管理', icon: 'star' },
    { key: 'works', label: '外链作品', icon: 'layers' },
    { key: 'images', label: '图片管理', icon: 'image' },
    { key: 'media', label: '媒体管理', icon: 'layers' },
    { key: 'requests', label: '阅读申请', icon: 'lock' },
    { key: 'moderation', label: '审核队列', icon: 'check' },
    { key: 'ai-feedback', label: 'AI 反馈', icon: 'spark' },
    { key: 'notices', label: '全站通知', icon: 'bell' }
  ]
  if (isSuper.value) {
    list.push(
      { key: 'users', label: '用户与权限', icon: 'user' },
      { key: 'access', label: '注册与邀请', icon: 'follow' },
      { key: 'storage', label: '存储设置', icon: 'cloud' },
      { key: 'ai', label: 'AI 摘要', icon: 'spark' },
      { key: 'settings', label: '站点设置', icon: 'settings' },
      { key: 'logs', label: '操作日志', icon: 'clock' }
    )
  }
  return list
})

async function loadStats() {
  const { stale, value, error } = await statsGuard.run(({ signal }) => api.get('/admin/stats', undefined, { signal }))
  if (stale) return
  if (error) toastError(error)
  else stats.value = value
}

async function loadAccessRequests() {
  const { stale, value, error } = await accessRequestsGuard.run(({ signal }) =>
    api.get('/me/access-requests', undefined, { signal })
  )
  if (stale) return
  if (error) toastError(error)
  else accessRequests.value = value.items || []
}

async function loadAISummary() {
  const { stale, value, error } = await aiSummaryGuard.run(({ signal }) => api.get('/admin/ai-summary', undefined, { signal }))
  if (stale) return
  if (error) return toastError(error)
  Object.assign(aiSummaryInfo, value)
  aiSummaryForm.enabled = Boolean(value.enabled)
  aiSummaryForm.provider = value.provider || 'anthropic'
  aiSummaryForm.model = value.model || value.providers?.[0]?.models?.[0]?.id || ''
  aiSummaryForm.apiKey = ''
}

function onAIProviderChange(id) {
  const provider = aiSummaryInfo.providers.find((item) => item.id === id)
  aiSummaryForm.provider = id
  aiSummaryForm.model = provider?.models?.[0]?.id || ''
}

async function saveAISummary() {
  savingAISummary.value = true
  try {
    const data = await api.put('/admin/ai-summary', {
      enabled: aiSummaryForm.enabled,
      provider: aiSummaryForm.provider,
      model: aiSummaryForm.model,
      apiKey: aiSummaryForm.apiKey.trim()
    })
    Object.assign(aiSummaryInfo, data)
    aiSummaryForm.apiKey = ''
    toast('AI 摘要设置已保存')
  } catch (err) {
    toastError(err)
  } finally {
    savingAISummary.value = false
  }
}

async function clearAISummary() {
  if (!(await confirmDialog({ title: '清除 AI 摘要配置', message: '清除网页端 AI 摘要配置？清除后编辑器将不再显示 AI 摘要按钮。', confirmText: '清除', danger: true }))) return
  clearingAISummary.value = true
  try {
    const data = await api.del('/admin/ai-summary')
    Object.assign(aiSummaryInfo, data)
    aiSummaryForm.enabled = false
    aiSummaryForm.apiKey = ''
    toast('AI 摘要配置已清除')
  } catch (err) {
    toastError(err)
  } finally {
    clearingAISummary.value = false
  }
}

// 回退到实际可用的 tab 时必须同步 URL：否则地址栏仍停在非法 tab 上，
// 复制链接会回到同一错位状态，点同名 tab 也会被 setTab 的 "值相同就早退" 吞掉。
function fallbackTab(key) {
  tab.value = key
  if (String(route.query.tab || '') === key) return
  router.replace({ query: { ...route.query, tab: key } })
}

function normalizeTab() {
  if (!tabs.value.some((item) => item.key === tab.value)) fallbackTab('overview')
}

async function loadTab() {
  normalizeTab()
  if (selfLoadedTabs.has(tab.value)) return
  tabLoading.value = true
  try {
    if (tab.value === 'ai') {
      if (!isSuper.value) {
        fallbackTab('overview')
        await loadStats()
      } else {
        await loadAISummary()
      }
    }
  } finally {
    tabLoading.value = false
  }
}

function setTab(key) {
  if (tab.value === key) return
  tab.value = key
  router.replace({ path: '/admin', query: { tab: key } })
  loadTab()
}

watch(
  () => route.query.tab,
  (value) => {
    const next = String(value || 'overview')
    if (!tabs.value.some((item) => item.key === next)) {
      fallbackTab('overview')
      return
    }
    if (next !== tab.value) {
      tab.value = next
      loadTab()
    }
  }
)

onMounted(async () => {
  await refreshMe()
  if (!staff.value) {
    toast('需要管理员权限')
    router.replace('/')
    return
  }
  normalizeTab()
  await loadTab()
  if (tab.value !== 'requests') loadAccessRequests()
  // 已拆出的面板挂载后才发 loaded，首屏遮罩由 onPanelLoaded 揭开，时序与原先一致。
  if (!selfLoadedTabs.has(tab.value)) loading.value = false
})
</script>

<template>
  <div class="page admin-page">
    <header class="page-hero container">
      <span class="eyebrow">后台</span>
      <div class="page-hero-row">
        <div>
          <h1>管理后台</h1>
          <p class="page-lede">写作、内容、站点设置与权限。只有超级管理员和管理员可以进入这里。</p>
        </div>
        <RouterLink to="/" class="text-link">返回站点 <Icon name="arrowRight" :size="14" /></RouterLink>
      </div>
    </header>

    <div v-if="loading" class="container page-loading">
      <p class="muted loading-line">正在打开后台…</p>
    </div>

    <div v-if="staff" v-show="!loading" class="container me-layout">
      <aside class="me-side">
        <div class="me-card">
          <UserAvatar :username="auth.user.username" :nickname="auth.user.nickname" :size="72" />
          <h2>{{ auth.user.nickname }}</h2>
          <span class="me-handle">@{{ auth.user.username }}</span>
          <span class="badge badge-admin">{{ roleLabel(auth.user.role) }}</span>
          <p>{{ isSuper ? '你可以写作、管理全部内容，并设置管理员。' : '你可以写作和管理自己的内容。' }}</p>
          <RouterLink :to="`/u/${auth.user.username}`" class="text-link">查看公开主页</RouterLink>
        </div>

        <nav class="me-nav">
          <button
            v-for="item in tabs"
            :key="item.key"
            type="button"
            :class="{ active: tab === item.key }"
            @click="setTab(item.key)"
          >
            <Icon :name="item.icon" :size="16" />
            <span>{{ item.label }}</span>
            <span v-if="item.key === 'requests' && pendingAccess" class="me-nav-count">{{ pendingAccess }}</span>
          </button>
        </nav>
      </aside>

      <section class="me-main">
        <OverviewPanel v-if="tab === 'overview'" @loaded="onPanelLoaded" />

        <DashboardPanel v-else-if="tab === 'dashboard'" @loaded="onPanelLoaded" />

        <ContentsPanel v-else-if="tab === 'content'" @loaded="onPanelLoaded" />

        <CategoriesPanel v-else-if="tab === 'categories'" @loaded="onPanelLoaded" />

        <SeriesPanel v-else-if="tab === 'series'" @loaded="onPanelLoaded" />

        <ProjectsPanel v-else-if="tab === 'projects'" @loaded="onPanelLoaded" />
        <WorksPanel v-else-if="tab === 'works'" @loaded="onPanelLoaded" />

        <ImagesPanel v-else-if="tab === 'images'" @loaded="onPanelLoaded" />

        <MediaPanel v-else-if="tab === 'media'" @loaded="onPanelLoaded" />

        <RequestsPanel v-else-if="tab === 'requests'" @loaded="onPanelLoaded" @sync="accessRequests = $event" />

        <ModerationPanel v-else-if="tab === 'moderation'" @loaded="onPanelLoaded" />

        <AiFeedbackPanel v-else-if="tab === 'ai-feedback' && staff" @loaded="onPanelLoaded" />

        <UsersPanel v-else-if="tab === 'users' && isSuper" @loaded="onPanelLoaded" />

        <NoticesPanel v-else-if="tab === 'notices'" @loaded="onPanelLoaded" />

        <SettingsPanel v-else-if="tab === 'settings' && isSuper" @loaded="onPanelLoaded" />

        <AccessPanel v-else-if="tab === 'access' && isSuper" @loaded="onPanelLoaded" />

        <StoragePanel v-else-if="tab === 'storage' && isSuper" @loaded="onPanelLoaded" />

        <div v-else-if="tab === 'ai' && isSuper" class="panel">
          <header class="panel-head">
            <h2>AI 摘要</h2>
            <p>配置编辑器里的「AI 摘要」使用哪个服务商。没有配置或关闭时，编辑器不会显示这个按钮。</p>
          </header>

          <p v-if="tabLoading" class="muted loading-line">正在加载 AI 摘要设置…</p>
          <form v-else class="settings-form" @submit.prevent="saveAISummary">
            <div class="storage-current">
              <span class="badge" :class="aiSummaryInfo.enabled ? 'badge-live' : 'badge-draft'">
                {{ aiSummaryInfo.enabled ? '已启用' : '未启用' }}
              </span>
              <span>配置来源：{{ aiSourceLabel }}</span>
              <span v-if="aiSummaryInfo.hasKey" class="hint">已保存 API Key，留空保存会保持不变。</span>
              <span v-if="aiSummaryInfo.error" class="form-error">{{ aiSummaryInfo.error }}</span>
            </div>

            <label class="switch-row">
              <input v-model="aiSummaryForm.enabled" type="checkbox" />
              <span>
                <strong>启用 AI 摘要</strong>
                <small>只有开启且配置了 Key 时，编辑器才会显示「AI 摘要」。</small>
              </span>
            </label>

            <div class="form-row">
              <div class="field">
                <label for="ai-summary-provider">服务商</label>
                <SelectBox
                  id="ai-summary-provider"
                  v-model="aiSummaryForm.provider"
                  :options="aiProviderSelectOptions"
                  @update:model-value="onAIProviderChange"
                />
              </div>
              <div class="field">
                <label for="ai-summary-model">模型</label>
                <SelectBox id="ai-summary-model" v-model="aiSummaryForm.model" :options="aiModelSelectOptions" />
              </div>
            </div>

            <div class="field">
              <label for="ai-summary-key">API Key</label>
              <PasswordInput
                id="ai-summary-key"
                v-model="aiSummaryForm.apiKey"
                autocomplete="off"
                :placeholder="aiSummaryInfo.hasKey ? '已配置，留空保持不变' : '填写服务商的 API Key'"
              />
              <span class="hint">
                Key 会使用 <code>FOLIO_SECRET</code> 加密保存，接口不会回显。本站不提供 Key，费用由站点账号承担。
              </span>
            </div>

            <div class="form-actions">
              <button
                v-if="aiSummaryInfo.source === 'database'"
                class="btn btn-ghost btn-sm"
                type="button"
                :disabled="clearingAISummary"
                @click="clearAISummary"
              >
                {{ clearingAISummary ? '清除中…' : '清除网页配置' }}
              </button>
              <button class="btn btn-primary btn-sm" type="submit" :disabled="savingAISummary">
                {{ savingAISummary ? '保存中…' : '保存设置' }}
              </button>
            </div>
          </form>
        </div>

        <LogsPanel v-else-if="tab === 'logs' && isSuper" @loaded="onPanelLoaded" />
      </section>
    </div>
  </div>
</template>
