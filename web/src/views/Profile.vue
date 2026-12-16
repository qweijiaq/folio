<script setup>
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { api } from '../api/client'
import { auth } from '../stores/auth'
import { toastError } from '../stores/toast'
import { formatDate, roleLabel } from '../utils/format'
import CoverImage from '../components/CoverImage.vue'
import UserAvatar from '../components/UserAvatar.vue'
import DocCard from '../components/DocCard.vue'
import EmptyState from '../components/EmptyState.vue'
import Pagination from '../components/Pagination.vue'
import Icon from '../components/Icon.vue'
import { usePageMeta } from '../composables/usePageMeta'
import { useGuardedAsync } from '../composables/useRequest'
import '../styles/pages/misc.css'
import '../styles/pages/ask.css'
import '../styles/pages/site-misc.css'
import '../styles/pages/admin.css'

const route = useRoute()
const { run: guardedRun } = useGuardedAsync()

const profile = ref(null)
const loading = ref(true)
const notFound = ref(false)
const tab = ref('articles')
const docs = ref([])
// 列表分页：角标用服务端全量 counts，列表必须能翻到对应条数，否则会出现
// 「文章 50」却只展示 12 条、后面 38 条无处可看的口径断裂。
const docPage = ref(1)
const docTotal = ref(0)
const docPageSize = 12
const tabLoading = ref(false)

usePageMeta(() => {
  const current = profile.value
  // 读者不存在：不给自指 canonical，也不让收录。
  if (notFound.value) {
    return { title: '读者不存在', description: '用户名可能写错了，或者这个账号已经离开。', noindex: true }
  }
  if (!current) return { title: '读者主页', description: '知微读者主页' }
  const user = current.user
  const image = `/api/art/cover.png?seed=${encodeURIComponent(user.username)}&kind=user`
  return {
    title: user.nickname,
    description: user.bio || '知微读者主页',
    image,
    type: 'profile',
    url: `/u/${user.username}`,
    username: user.username,
    jsonLd: {
      '@context': 'https://schema.org',
      '@type': 'ProfilePage',
      mainEntity: {
        '@type': 'Person',
        name: user.nickname,
        alternateName: user.username,
        description: user.bio || '',
        url: `${window.location.origin}/u/${user.username}`,
        image: new URL(image, window.location.origin).href
      }
    }
  }
})

const username = computed(() => String(route.params.username || ''))
const isSelf = computed(() => profile.value?.isSelf)

const settings = computed(() => profile.value?.settings || {
  openPrivateChat: true,
})
const tabs = computed(() => [
    { key: 'articles', label: '文章', count: profile.value?.counts?.articles ?? 0 },
    { key: 'docs', label: '文档', count: profile.value?.counts?.docs ?? 0 }
])

// loadProfile 加载用户公开主页信息。
async function loadProfile() {
  loading.value = true
  notFound.value = false
  const { stale, value, error } = await guardedRun(({ signal }) =>
    api.get(`/users/${username.value}`, undefined, { signal })
  )
  if (stale) return
  loading.value = false
  if (error) {
    if (error.status === 404) notFound.value = true
    else toastError(error)
    return
  }
  profile.value = value
  docPage.value = 1
  tab.value = 'articles'
  await loadTab()
}

// loadTab 加载用户主页当前标签的数据。
async function loadTab() {
  if (!profile.value) return
  tabLoading.value = true
  docs.value = []
  const { stale, error } = await guardedRun(async ({ signal }) => {
    const data = await api.get(
      '/docs',
      {
        author: username.value,
        kind: tab.value === 'articles' ? 'article' : 'doc',
        page: docPage.value,
        pageSize: docPageSize
      },
      { signal }
    )
    docs.value = data.items
    docTotal.value = data.total || 0
  })
  if (stale) return
  tabLoading.value = false
  if (error) toastError(error)
}

// setTab 切换用户主页标签。
function setTab(key) {
  if (tab.value === key) return
  tab.value = key
  docPage.value = 1
  loadTab()
}

// 翻页：只对文章/文档 tab 生效，滚动回列表顶部。
function changeDocPage(value) {
  docPage.value = value
  loadTab()
  nextTick(() => document.querySelector('.profile-body')?.scrollIntoView({ behavior: 'smooth', block: 'start' }))
}

onMounted(loadProfile)
watch(username, loadProfile)
</script>

<template>
  <div class="page profile-page">
    <div v-if="loading" class="container page-loading">
      <p class="muted loading-line">正在加载主页…</p>
    </div>
    <div v-else-if="notFound" class="container page-loading">
      <EmptyState icon="user" title="找不到这位读者" description="用户名可能写错了，或者这个账号已经离开。">
        <RouterLink to="/" class="btn btn-ghost btn-sm">回到首页</RouterLink>
      </EmptyState>
    </div>

    <template v-else-if="profile">
      <div class="profile-banner">
        <CoverImage :seed="profile.user.username" :title="profile.user.nickname" kind="user" />
        <div class="profile-banner-fade"></div>
      </div>

      <div class="container profile-head">
        <div class="profile-avatar">
          <UserAvatar :username="profile.user.username" :nickname="profile.user.nickname" :size="104" />
        </div>
        <div class="profile-identity">
          <div class="profile-name-row">
            <h1>{{ profile.user.nickname }}</h1>
            <span class="profile-handle">@{{ profile.user.username }}</span>
            <span v-if="['super_admin', 'admin'].includes(profile.user.role)" class="badge badge-admin">
              {{ roleLabel(profile.user.role) }}
            </span>
          </div>
          <p class="profile-bio">{{ profile.user.bio || '这个人还没有写简介。' }}</p>
          <p class="profile-joined">加入于 {{ formatDate(profile.user.createdAt) }}</p>
        </div>
        <div class="profile-actions">
          <RouterLink v-if="isSelf" to="/me" class="btn btn-ghost btn-sm">
            <Icon name="settings" :size="15" /> 编辑资料
          </RouterLink>
          <template v-else>
            <RouterLink
              v-if="auth.user && settings.openPrivateChat"
              :to="{ path: '/messages', query: { tab: 'messages', with: profile.user.username } }"
              class="btn btn-ghost btn-sm"
            >
              <Icon name="message" :size="15" /> 私信
            </RouterLink>
            <span v-else-if="auth.user" class="profile-chat-closed">对方关闭了私信</span>
          </template>
        </div>
      </div>

      <div class="container profile-body">
        <div class="tabs">
          <button v-for="item in tabs" :key="item.key" type="button" :class="{ active: tab === item.key }" @click="setTab(item.key)">
            {{ item.label }} <span>{{ item.count }}</span>
          </button>
        </div>

        <p v-if="tabLoading" class="muted loading-line">正在加载…</p>

        <template v-else>
          <div>
            <EmptyState
              v-if="!docs.length && !docTotal"
              icon="feather"
              :title="tab === 'articles' ? '还没有公开文章' : '还没有公开文档'"
              description="内容会在这里按时间排列。"
            />
            <div v-else-if="docs.length" class="doc-grid">
              <DocCard v-for="doc in docs" :key="doc.id" :doc="doc" />
            </div>
          </div>
          <Pagination v-if="docTotal > docPageSize" :page="docPage" :total="docTotal" :page-size="docPageSize" @change="changeDocPage" />
        </template>
      </div>
    </template>
  </div>
</template>
