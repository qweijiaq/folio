<script setup>
import { usePanelSwap } from '../composables/usePanelSwap'
import AttachmentsPanel from './admin/AttachmentsPanel.vue'
import PanelDialog from '../components/PanelDialog.vue'
import PanelNav from '../components/PanelNav.vue'
import SectionHeading from '../components/SectionHeading.vue'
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
import DashboardPanel from './admin/DashboardPanel.vue'
import ContentsPanel from './admin/ContentsPanel.vue'
import CategoriesPanel from './admin/CategoriesPanel.vue'
import SeriesPanel from './admin/SeriesPanel.vue'
import ProjectsPanel from './admin/ProjectsPanel.vue'
import ImagesPanel from './admin/ImagesPanel.vue'
import RequestsPanel from './admin/RequestsPanel.vue'
import UsersPanel from './admin/UsersPanel.vue'
import InviteDialog from './admin/InviteDialog.vue'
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

const tab = ref(String(route.query.tab || 'content'))
const { visibleTab, changing, panels, onPanelLoaded } = usePanelSwap(tab)
const tabLoading = ref(tab.value === 'ai')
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
const selfLoadedTabs = new Set(['system', 'attachments', 'invites', 'dashboard', 'content', 'categories', 'series', 'projects', 'images', 'requests', 'users', 'access', 'storage', 'settings', 'logs'])

// 每个壳层 loader 一个守卫实例：它们会在 tab 切换/首屏时并发，互不应取消对方。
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
const userSection = computed(() => isSuper.value && ['users', 'invites'].includes(tab.value))
const dialog = computed(() => userSection.value ? route.query.dialog : '')
const accessPanel = ref(null)
const inviteVersion = ref(0)
function showDialog(value) {
  router.replace({ query: { ...route.query, dialog: value || undefined } })
}
const pendingAccess = computed(() => accessRequests.value.filter((item) => item.status === 'pending').length)

const tabGroups = computed(() => {
  const superUser = isSuper.value
  const grants = accessRequests.value.length || tab.value === 'requests'
  return [
    { label: '创作', items: [
      { label: '内容管理', icon: 'edit', count: pendingAccess.value, pages: [['content', '全部内容'], ['categories', '分类'], ['series', '合集'], ...(grants ? [['requests', '阅读授权']] : [])] },
      { label: '项目管理', icon: 'star', pages: [['projects', '项目']] },
      { label: '文件管理', icon: 'image', pages: [['images', '图片列表'], ['attachments', '附件'], ...(superUser ? [['storage', '存储设置']] : [])] }
    ] },
    { label: '运营', items: [
      { label: '数据与日志', icon: 'chart', pages: [['dashboard', '阅读统计'], ...(superUser ? [['logs', '操作日志']] : [])] },
      ...(superUser ? [{ label: '用户管理', icon: 'user', pages: [['users', '用户列表'], ['invites', '邀请记录']] }] : [])
    ] },
    { label: '系统', items: [
      { label: superUser ? '站点设置' : '系统状态', icon: 'settings', pages: [
        ...(superUser ? [['settings', '基本设置'], ['ai', 'AI 摘要']] : []), ['system', '系统状态']
      ] }
    ] }
  ]
})
const tabs = computed(() => tabGroups.value.flatMap(group =>
  group.items.flatMap(item => item.pages.map(([key]) => ({ key })))))

// loadAccessRequests 刷新待处理的访问申请。
async function loadAccessRequests() {
  const { stale, value, error } = await accessRequestsGuard.run(({ signal }) =>
    api.get('/me/access-requests', undefined, { signal })
  )
  if (stale) return
  if (error) toastError(error)
  else accessRequests.value = value.items || []
}

// loadAISummary 加载 AI 摘要模型配置。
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

// onAIProviderChange 切换摘要服务商时重置模型选择。
function onAIProviderChange(id) {
  const provider = aiSummaryInfo.providers.find((item) => item.id === id)
  aiSummaryForm.provider = id
  aiSummaryForm.model = provider?.models?.[0]?.id || ''
}

// saveAISummary 保存 AI 摘要模型配置。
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

// clearAISummary 清除已保存的 AI 摘要配置。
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

// normalizeTab 校验并规范化后台标签名。
function normalizeTab() {
  if (!tabs.value.some((item) => item.key === tab.value)) fallbackTab('content')
}

// loadTab 按标签加载对应后台面板数据。
let aiRun = 0
async function loadTab() {
  normalizeTab()
  if (selfLoadedTabs.has(tab.value)) return
  const run = ++aiRun
  tabLoading.value = true
  try {
    if (tab.value === 'ai') {
      if (!isSuper.value) {
        fallbackTab('content')
      } else {
        await loadAISummary()
      }
    }
  } finally {
    if (run === aiRun) {
      tabLoading.value = false
      onPanelLoaded('ai')
    }
  }
}

// setTab 切换后台标签并同步地址栏。
function setTab(key) {
  if (tab.value === key) return
  router.replace({ path: '/admin', query: { tab: key } })
}

watch(
  () => route.query.tab,
  (value) => {
    const next = String(value || 'content')
    if (!tabs.value.some((item) => item.key === next)) {
      fallbackTab('content')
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
})
</script>

<template>
  <div class="page admin-page">
    <SectionHeading title="管理后台" seal="编务">
      <RouterLink to="/" class="text-link">返回站点 <Icon name="arrowRight" :size="14" /></RouterLink>
      <template #description>
        <p class="page-lede">写作、内容、站点设置与权限。只有超级管理员和管理员可以进入这里。</p>
      </template>
    </SectionHeading>

    <div v-if="staff" class="container me-layout">
      <aside class="me-side">
        <div class="me-card">
          <UserAvatar :username="auth.user.username" :nickname="auth.user.nickname" :size="72" />
          <h2>{{ auth.user.nickname }}</h2>
          <span class="me-handle">@{{ auth.user.username }}</span>
          <span class="badge badge-admin">{{ roleLabel(auth.user.role) }}</span>
          <p>{{ isSuper ? '你可以写作、管理全部内容，并设置管理员。' : '你可以写作和管理自己的内容。' }}</p>
          <RouterLink :to="`/u/${auth.user.username}`" class="text-link">查看公开主页</RouterLink>
        </div>

        <PanelNav :groups="tabGroups" :current="tab" label="后台分区" @select="setTab" />
      </aside>

      <section class="me-main" :aria-busy="changing || undefined">
        <PanelNav secondary :groups="tabGroups" :current="visibleTab" @select="setTab" />
        <div v-if="isSuper && ['users', 'invites'].includes(visibleTab)" class="form-actions" :inert="changing">
          <button type="button" class="btn btn-ghost btn-sm" @click="showDialog('access')">注册设置</button>
          <button type="button" class="btn btn-primary btn-sm" @click="showDialog('invite')">邀请用户</button>
        </div>
        <PanelDialog v-if="dialog === 'access'" title="注册设置" :busy="accessPanel?.savingAccess" @close="showDialog()">
          <AccessPanel ref="accessPanel" @saved="showDialog()" />
        </PanelDialog>
        <InviteDialog v-if="dialog === 'invite'" @close="showDialog()" @created="inviteVersion++" />
        <div v-for="pane in panels" :key="pane" v-show="pane === visibleTab" :inert="changing">
          <DashboardPanel v-if="pane === 'dashboard' || pane === 'system'" :key="pane" :system="pane === 'system'" @loaded="onPanelLoaded(pane)" />

          <ContentsPanel v-else-if="pane === 'content'" :requests="accessRequests" @loaded="onPanelLoaded(pane)" />

          <CategoriesPanel v-else-if="pane === 'categories'" @loaded="onPanelLoaded(pane)" />

          <SeriesPanel v-else-if="pane === 'series'" @loaded="onPanelLoaded(pane)" />

          <ProjectsPanel v-else-if="pane === 'projects'" @loaded="onPanelLoaded(pane)" />

          <ImagesPanel v-else-if="pane === 'images'" @loaded="onPanelLoaded(pane)" />


          <RequestsPanel v-else-if="pane === 'requests'" @loaded="onPanelLoaded(pane)" @sync="accessRequests = $event" />

          <UsersPanel v-else-if="pane === 'users' && isSuper" @loaded="onPanelLoaded(pane)" />

          <SettingsPanel v-else-if="pane === 'settings' && isSuper" @loaded="onPanelLoaded(pane)" />


          <AttachmentsPanel v-else-if="pane === 'attachments'" @loaded="onPanelLoaded(pane)" />
          <AccessPanel v-else-if="pane === 'invites' && isSuper" :key="inviteVersion" invites-only @loaded="onPanelLoaded(pane)" />
          <StoragePanel v-else-if="pane === 'storage' && isSuper" @loaded="onPanelLoaded(pane)" />

          <div v-else-if="pane === 'ai' && isSuper" class="panel">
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

          <LogsPanel v-else-if="pane === 'logs' && isSuper" @loaded="onPanelLoaded(pane)" />
        </div>
      </section>
    </div>
  </div>
</template>
