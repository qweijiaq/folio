<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../api/client'
import { auth } from '../stores/auth'
import { toast, toastError } from '../stores/toast'
import { usePageMeta } from '../composables/usePageMeta'
import { guardBusy } from '../composables/useRequest'
import MarkdownView from '../components/MarkdownView.vue'
import UserAvatar from '../components/UserAvatar.vue'
import EmptyState from '../components/EmptyState.vue'
import Icon from '../components/Icon.vue'
import '../styles/pages/ugc.css'

// 提问箱：匿名/实名提问，站主公开回答后展示。未回答的对公众不可见。
const loading = ref(true)
const items = ref([])
const draft = ref('')
const anonymous = ref(false)
const submitting = ref(false)
const justSubmitted = ref(false)

const canAsk = computed(() => Boolean(auth.user))

usePageMeta(() => ({
  title: '提问箱',
  description: '有问题尽管问，站主会公开回答。',
  image: '/api/art/cover.png?seed=site-questions&kind=site',
  url: '/questions'
}))

async function load() {
  loading.value = true
  try {
    const data = await api.get('/questions', { pageSize: 30 })
    items.value = data.items || []
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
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
</script>

<template>
  <div class="page list-page ugc-page">
    <header class="page-hero container">
      <span class="eyebrow">互动</span>
      <div class="page-hero-row">
        <div>
          <h1>提问箱</h1>
          <p class="page-lede">有问题尽管问，站主会公开回答。</p>
        </div>
      </div>
    </header>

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

      <div v-if="loading" class="resources-loading">正在加载…</div>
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
    </div>
  </div>
</template>
