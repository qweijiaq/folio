<script setup>
import { computed, ref } from 'vue'
import { api } from '../api/client'
import { auth } from '../stores/auth'
import CoverImage from './CoverImage.vue'
import Icon from './Icon.vue'

// AI 对话式导航：自然语言提问 → 带理由的推荐卡片。明确标注「AI 推荐，可能不准确」。
const query = ref('')
const loading = ref(false)
const error = ref('')
const answer = ref('')
const picks = ref([])
const loggedIn = computed(() => Boolean(auth.user))

async function ask() {
  if (loading.value) return
  const q = query.value.trim()
  if (q.length < 2) {
    error.value = '再多写几个字，让 AI 知道你想找什么'
    return
  }
  if (!loggedIn.value) {
    error.value = '登录后才能使用 AI 找内容'
    return
  }
  loading.value = true
  error.value = ''
  answer.value = ''
  picks.value = []
  try {
    const data = await api.post('/ai/navigate', { query: q })
    answer.value = data.answer || ''
    picks.value = (data.picks || []).map((pick) => ({ ...pick }))
  } catch (err) {
    error.value = err.message || 'AI 推荐暂时不可用，请稍后再试'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="navigate-panel">
    <form class="search-form" @submit.prevent="ask">
      <Icon name="spark" :size="20" />
      <input v-model="query" type="search" placeholder="用一句话描述你想找的内容…" aria-label="问 AI 找内容" />
      <button class="btn btn-primary" type="submit" :disabled="loading">{{ loading ? '思考中…' : '问 AI 找' }}</button>
    </form>
    <p class="navigate-note">AI 推荐，可能不准确；只会在站内已发布内容里挑选。</p>

    <p v-if="error" class="navigate-error">{{ error }}</p>
    <template v-else-if="answer || picks.length">
      <p v-if="answer" class="navigate-answer">{{ answer }}</p>
      <ul v-if="picks.length" class="navigate-results">
        <li v-for="pick in picks" :key="pick.id" class="navigate-card">
          <RouterLink :to="`/articles/${pick.id}`" class="navigate-card-link">
            <span class="navigate-card-reason">{{ pick.reason }}</span>
            <span class="navigate-card-go">打开 <Icon name="arrowRight" :size="13" /></span>
          </RouterLink>
        </li>
      </ul>
      <p v-else class="muted">AI 没有挑出明确相关的内容，可以换个说法试试。</p>
    </template>
  </div>
</template>
