<script setup>
import SectionHeading from '../components/SectionHeading.vue'
import { computed, onMounted, ref, watch } from 'vue'
import { usePagedResources } from '../composables/usePagedResources'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import { auth } from '../stores/auth'
import { toast, toastError } from '../stores/toast'
import { usePageMeta } from '../composables/usePageMeta'
import { guardBusy } from '../composables/useRequest'
import MarkdownView from '../components/MarkdownView.vue'
import UserAvatar from '../components/UserAvatar.vue'
import EmptyState from '../components/EmptyState.vue'
import Pagination from '../components/Pagination.vue'
import Icon from '../components/Icon.vue'

import '../styles/pages/ugc.css'

// 提问箱：匿名/实名提问，站主公开回答后展示。未回答的对公众不可见。
// 分页以 URL 的 page 为唯一事实源。
const PAGE_SIZE = 20

const route = useRoute()
const router = useRouter()
const draft = ref('')
const anonymous = ref(false)
const submitting = ref(false)
const justSubmitted = ref(false)

const page = computed(() => Math.max(1, Number(route.query.page) || 1))
const canAsk = computed(() => Boolean(auth.user))

usePageMeta(() => ({
  title: '提问箱',
  description: '有问题尽管问，站主会公开回答。',
  image: '/api/art/cover.png?seed=site-questions&kind=site',
  url: '/questions'
}))

const { items, total, loading, load } = usePagedResources(
  '/questions', page, PAGE_SIZE, changePage
)

function changePage(p) {
  const query = { ...route.query }
  if (p > 1) query.page = String(p)
  else delete query.page
  router.replace({ query })
  window.scrollTo({ top: 0, behavior: 'smooth' })
}

async function submit() {
  if (!canAsk.value) {
    toast('登录后即可提问', 'info')
    return
  }
  const content = draft.value.trim()
  if (!content) return
  await guardBusy(submitting, async () => {
    try {
      await api.post('/questions', { content, anonymous: anonymous.value })
      draft.value = ''
      justSubmitted.value = true
      toast('已提交，等待回答')
    } catch (err) {
      toastError(err)
    }
  })
}

onMounted(load)
watch(page, load)
</script>

<template>
  <div class="page list-page ugc-page">
    <SectionHeading title="提问箱" seal="问答">
      <span class="page-count">{{ total }} 问</span>
    </SectionHeading>

    <div class="container ugc-container">
      <section class="question-compose">
        <textarea
          v-model="draft"
          class="shout-input"
          maxlength="1000"
          rows="3"
          placeholder="想问点什么…"
          :disabled="!canAsk"
        ></textarea>
        <div class="question-compose-actions">
          <label class="question-anon">
            <input v-model="anonymous" type="checkbox" /> 匿名提问
          </label>
          <RouterLink v-if="!canAsk" to="/login" class="btn btn-sm">登录后提问</RouterLink>
          <button v-else type="button" class="btn btn-primary btn-sm" :disabled="submitting || !draft.trim()" @click="submit">
            <Icon name="send" :size="14" /> 提问
          </button>
        </div>
        <p v-if="justSubmitted" class="shout-hint">已提交，回答后会自动公开。</p>
      </section>

      <div v-if="loading && !items.length" class="resources-loading">正在加载…</div>
      <EmptyState v-else-if="!items.length" icon="message" title="还没有问答" description="第一个提问会被公开回答。" />
      <ul v-else class="question-list">
        <li v-for="item in items" :key="item.id" class="question-item">
          <div class="question-q">
            <UserAvatar v-if="!item.anonymous && item.user" :username="item.user.username" :nickname="item.user.nickname" :size="28" />
            <span v-else class="question-anon-badge">匿名</span>
            <p>{{ item.content }}</p>
          </div>
          <div class="question-a">
            <span class="question-a-label">回答</span>
            <MarkdownView :source="item.answer" />
          </div>
        </li>
      </ul>
      <Pagination v-if="total" :inert="loading" :page="page" :total="total" :page-size="PAGE_SIZE" @change="changePage" />
    </div>
  </div>
</template>
