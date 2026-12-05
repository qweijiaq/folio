<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import { auth } from '../stores/auth'
import { toast, toastError } from '../stores/toast'
import { usePageMeta } from '../composables/usePageMeta'
import { guardBusy } from '../composables/useRequest'
import UserAvatar from '../components/UserAvatar.vue'
import EmptyState from '../components/EmptyState.vue'
import Pagination from '../components/Pagination.vue'
import Icon from '../components/Icon.vue'
import { shortDate } from '../utils/format'
import { resourceCrumbs } from '../data/siteMenu'
import PageBreadcrumb from '../components/PageBreadcrumb.vue'
import '../styles/pages/ugc.css'

// 留言墙：公开时间流（只显示 approved）；发布后提示“等待审核”。
// 内容纯文本渲染，绝不 v-html，避免 XSS。
// 分页以 URL 的 page 为唯一事实源，刷新/回退都能回到同一页。
const PAGE_SIZE = 20

const route = useRoute()
const router = useRouter()
const loading = ref(true)
const items = ref([])
const total = ref(0)
const draft = ref('')
const submitting = ref(false)
const justSubmitted = ref(false)

const page = computed(() => Math.max(1, Number(route.query.page) || 1))
const canPost = computed(() => Boolean(auth.user))
const crumbs = resourceCrumbs('/shouts')

usePageMeta(() => ({
  title: '留言墙',
  description: '路过可以留一句话，审核后公开。',
  image: '/api/art/cover.png?seed=site-shouts&kind=site',
  url: '/shouts'
}))

async function load() {
  loading.value = true
  try {
    const data = await api.get('/shouts', { page: page.value, pageSize: PAGE_SIZE })
    items.value = data.items || []
    total.value = data.total || 0
    // 删改或筛掉后当前页可能空掉：回退一页重取，别停在空白页。
    if (!items.value.length && page.value > 1 && total.value > 0) {
      changePage(page.value - 1)
    }
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
}

function changePage(p) {
  const query = { ...route.query }
  if (p > 1) query.page = String(p)
  else delete query.page
  router.replace({ query })
  window.scrollTo({ top: 0, behavior: 'smooth' })
}

async function submit() {
  if (!canPost.value) {
    toast('登录后即可留言', 'info')
    return
  }
  const content = draft.value.trim()
  if (!content) return
  await guardBusy(submitting, async () => {
    try {
      await api.post('/shouts', { content })
      draft.value = ''
      justSubmitted.value = true
      toast('已提交，等待审核')
    } catch (err) {
      toastError(err)
    }
  })
}

watch(page, load)
onMounted(load)
</script>

<template>
  <div class="page list-page ugc-page">
    <header class="page-hero container">
      <PageBreadcrumb :items="crumbs" />
      <span class="eyebrow">互动</span>
      <div class="page-hero-row">
        <div>
          <h1>留言墙</h1>
          <p class="page-lede">路过可以留一句话，审核后公开。</p>
        </div>
        <span class="page-count">{{ total }} 条</span>
      </div>
    </header>

    <div class="container ugc-container">
      <section class="shout-compose">
        <textarea
          v-model="draft"
          class="shout-input"
          maxlength="500"
          rows="3"
          placeholder="说点什么…（纯文本，审核后公开）"
          :disabled="!canPost"
        ></textarea>
        <div class="shout-compose-actions">
          <span class="shout-count">{{ draft.length }}/500</span>
          <RouterLink v-if="!canPost" to="/login" class="btn btn-sm">登录后留言</RouterLink>
          <button v-else type="button" class="btn btn-primary btn-sm" :disabled="submitting || !draft.trim()" @click="submit">
            <Icon name="send" :size="14" /> 发布
          </button>
        </div>
        <p v-if="justSubmitted" class="shout-hint">已提交，审核通过后会出现在下方。</p>
      </section>

      <div v-if="loading" class="resources-loading">正在加载…</div>
      <EmptyState v-else-if="!items.length" icon="feather" title="还没有留言" description="成为第一个留言的人。" />
      <ul v-else class="shout-stream">
        <li v-for="item in items" :key="item.id" class="shout-item">
          <UserAvatar :username="item.user?.username" :nickname="item.user?.nickname" :size="32" />
          <div class="shout-body">
            <div class="shout-head">
              <span class="shout-name">{{ item.user?.nickname || '访客' }}</span>
              <span class="shout-time">{{ shortDate(item.createdAt) }}</span>
            </div>
            <p class="shout-content">{{ item.content }}</p>
          </div>
        </li>
      </ul>
      <Pagination v-if="!loading" :page="page" :total="total" :page-size="PAGE_SIZE" @change="changePage" />
    </div>
  </div>
</template>
