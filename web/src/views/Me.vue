<script setup>
import PanelNav from '../components/PanelNav.vue'
import SectionHeading from '../components/SectionHeading.vue'
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import { auth, refreshMe } from '../stores/auth'
import { roleLabel } from '../utils/format'
import UserAvatar from '../components/UserAvatar.vue'
import Icon from '../components/Icon.vue'
import { usePageMeta } from '../composables/usePageMeta'
import ProfilePanel from './me/ProfilePanel.vue'
import SecurityPanel from './me/SecurityPanel.vue'
import PrivacyPanel from './me/PrivacyPanel.vue'
import ReadingPanel from './me/ReadingPanel.vue'
import RequestsPanel from './me/RequestsPanel.vue'
import '../styles/pages/me.css'
import '../styles/pages/admin.css'
import '../styles/pages/ask.css'
import '../styles/pages/site-misc.css'

const route = useRoute()
const router = useRouter()

usePageMeta(() => ({ title: '个人空间', description: '管理知微账号资料', noindex: true }))

const tab = ref(String(route.query.tab || 'profile'))
const loading = ref(true)
// emailEnabled 仍在这里拉取：请求时机与拆分前一致（refreshMe 后立即发起，不等面板挂载）。
const emailEnabled = ref(false)

const staff = computed(() => ['super_admin', 'admin'].includes(auth.user?.role))

const tabGroups = computed(() => [{
  label: '',
  items: [
    { label: '个人资料', icon: 'user', pages: [['profile', '个人资料']] },
    { label: '我的阅读', icon: 'bookmark', pages: [
      ['favorites', '收藏'], ['history', '浏览历史'],
      ...(auth.user?.hasAccessHistory || tab.value === 'requests' ? [['requests', '阅读授权']] : [])
    ] },
    { label: '账号设置', icon: 'settings', pages: [['security', '登录与安全'], ['privacy', '消息偏好']] }
  ]
}])
const tabs = computed(() => tabGroups.value.flatMap(group =>
  group.items.flatMap(item => item.pages.map(([key]) => ({ key })))))

// 已拆分出的面板：自己负责挂载即加载，壳层不再在 loadTab 里替它拉数据。
function onPanelLoaded() {
  loading.value = false
}

// 回退到实际可用的 tab 时必须同步 URL：否则地址栏仍停在非法 tab 上，
// 复制链接会回到同一错位状态，点同名 tab 也会被 setTab 的 "值相同就早退" 吞掉。
function fallbackTab(key) {
  tab.value = key
  if (String(route.query.tab || '') === key) return
  router.replace({ query: { ...route.query, tab: key } })
}

// normalizeTab 校验并规范化个人中心标签。
function normalizeTab() {
  if (!tabs.value.some((item) => item.key === tab.value)) fallbackTab('profile')
}

// setTab 切换个人中心标签并同步地址栏。
function setTab(key) {
  if (tab.value === key) return
  tab.value = key
  router.replace({ path: '/me', query: { tab: key } })
  // 面板重挂载后自行加载，tabLoading 由面板内部 loading 承担。
}

watch(
  () => route.query.tab,
  (value) => {
    const next = String(value || 'profile')
    if (!tabs.value.some((item) => item.key === next)) {
      fallbackTab('profile')
      return
    }
    if (next !== tab.value) {
      tab.value = next
    }
  }
)

onMounted(async () => {
  await refreshMe()
  if (!auth.user) {
    router.replace({ path: '/login', query: { redirect: '/me' } })
    return
  }
  normalizeTab()
  api.get('/auth/email/status').then((data) => {
    emailEnabled.value = Boolean(data.enabled)
  }).catch(() => {
    emailEnabled.value = false
  })
  // 首屏遮罩由面板 loaded 事件揭开，时序与原 loadTab 后 loading=false 一致。
})
</script>

<template>
  <div class="page me-page">
    <SectionHeading title="个人空间" seal="自留" motif="plum">
      <template #description>
        <p class="page-lede">管理个人资料、阅读记录和账号设置。</p>
      </template>
    </SectionHeading>

    <div v-if="loading" class="container page-loading">
      <p class="muted loading-line">正在整理你的空间…</p>
    </div>

    <div v-if="auth.user" v-show="!loading" class="container me-layout">
      <aside class="me-side">
        <div class="me-card">
          <UserAvatar :username="auth.user.username" :nickname="auth.user.nickname" :size="72" />
          <h2>{{ auth.user.nickname }}</h2>
          <span class="me-handle">@{{ auth.user.username }}</span>
          <span v-if="staff" class="badge badge-admin">{{ roleLabel(auth.user.role) }}</span>
          <p>{{ auth.user.bio || '还没有写简介。' }}</p>
          <RouterLink :to="`/u/${auth.user.username}`" class="text-link">查看公开主页</RouterLink>
          <RouterLink v-if="staff" to="/admin" class="btn btn-ghost btn-sm admin-entry">
            <Icon name="settings" :size="14" /> 进入管理后台
          </RouterLink>
        </div>

        <PanelNav :groups="tabGroups" :current="tab" label="个人中心分区" @select="setTab" />
      </aside>

      <section class="me-main">
        <PanelNav secondary :groups="tabGroups" :current="tab" @select="setTab" />
        <ProfilePanel v-if="tab === 'profile'" @loaded="onPanelLoaded" />

        <SecurityPanel v-else-if="tab === 'security'" :email-enabled="emailEnabled" @loaded="onPanelLoaded" />

        <PrivacyPanel v-else-if="tab === 'privacy'" @loaded="onPanelLoaded" />


        <ReadingPanel v-else-if="tab === 'favorites' || tab === 'history'" :history="tab === 'history'" @loaded="onPanelLoaded" />
        <RequestsPanel v-else-if="tab === 'requests'" @loaded="onPanelLoaded" />
      </section>
    </div>
  </div>
</template>
