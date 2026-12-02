<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../../api/client'
import { auth } from '../../stores/auth'
import { toastError } from '../../stores/toast'
import { useGuardedAsync } from '../../composables/useRequest'
import Icon from '../../components/Icon.vue'

const emit = defineEmits(['loaded'])

const { run: guardedRun } = useGuardedAsync()

const loading = ref(true)
const stats = ref(null)

const isSuper = computed(() => auth.user?.role === 'super_admin')
const siteStats = computed(() => stats.value?.site || {})
const myStats = computed(() => stats.value?.mine || {})

async function loadStats() {
  const { stale, value, error } = await guardedRun(({ signal }) => api.get('/admin/stats', undefined, { signal }))
  if (stale) return
  if (error) toastError(error)
  else stats.value = value
  loading.value = false
  emit('loaded')
}

onMounted(loadStats)
</script>

<template>
  <div class="panel">
    <header class="panel-head">
      <h2>概览</h2>
      <p>{{ isSuper ? '全站数据与你的创作概况。' : '站点公开数据与你的创作概况。' }}</p>
    </header>

    <p v-if="loading" class="muted loading-line">正在加载…</p>
    <template v-else>
      <div class="admin-stat-grid">
        <div class="admin-stat">
          <span>已发布文章</span>
          <strong>{{ siteStats.articles || 0 }}</strong>
        </div>
        <div class="admin-stat">
          <span>已发布文档</span>
          <strong>{{ siteStats.docs || 0 }}</strong>
        </div>
        <div class="admin-stat">
          <span>读者</span>
          <strong>{{ siteStats.users || 0 }}</strong>
        </div>
        <div class="admin-stat">
          <span>评论</span>
          <strong>{{ siteStats.comments || 0 }}</strong>
        </div>
        <div class="admin-stat">
          <span>累计阅读</span>
          <strong>{{ siteStats.views || 0 }}</strong>
        </div>
        <div class="admin-stat">
          <span>点赞 / 收藏</span>
          <strong>{{ siteStats.likes || 0 }} / {{ siteStats.favorites || 0 }}</strong>
        </div>
      </div>

      <div class="admin-note">
        <span>我的内容</span>
        <p>{{ myStats.articles || 0 }} 篇文章、{{ myStats.docs || 0 }} 篇文档，其中 {{ myStats.drafts || 0 }} 篇草稿、{{ myStats.scheduled || 0 }} 篇定时发布。</p>
      </div>

      <div class="admin-quick">
        <RouterLink to="/write" class="btn btn-primary btn-sm">
          <Icon name="edit" :size="15" /> 写文章
        </RouterLink>
        <RouterLink to="/write?kind=doc" class="btn btn-ghost btn-sm">
          <Icon name="plus" :size="15" /> 新建文档
        </RouterLink>
        <RouterLink v-if="isSuper" :to="{ path: '/admin', query: { tab: 'users' } }" class="btn btn-ghost btn-sm">
          <Icon name="user" :size="15" /> 用户与权限
        </RouterLink>
      </div>
    </template>
  </div>
</template>
