<script setup>
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import { api } from '../api/client'
import { site } from '../stores/site'
import { usePageMeta } from '../composables/usePageMeta'
import '../styles/pages/showcase-tools.css'

usePageMeta(() => ({ title: '邮件周报', description: '订阅每周精选文章。', noindex: true }))

const route = useRoute()
const email = ref('')
const submitting = ref(false)
const message = ref('')
const error = ref('')
const status = computed(() => String(route.query.status || ''))

// 确认/退订后的结果提示（来自后端 302 跳转的 status）。
const resultText = computed(() => {
  if (status.value === 'confirmed') return '订阅已确认，下周开始你会收到第一封。'
  if (status.value === 'invalid') return '链接无效或已过期，请重新订阅。'
  return ''
})

async function subscribe() {
  if (submitting.value) return
  error.value = ''
  message.value = ''
  const value = email.value.trim()
  if (!/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(value)) {
    error.value = '邮箱格式不正确'
    return
  }
  submitting.value = true
  try {
    const data = await api.post('/weekly/subscribe', { email: value })
    message.value = data.message || '如果这个邮箱有效，确认信已发出。'
    email.value = ''
  } catch (err) {
    error.value = err.message || '订阅失败，请稍后再试'
  } finally {
    submitting.value = false
  }
}

</script>

<template>
  <div class="page weekly-page">
    <header class="page-hero container">
      <span class="eyebrow">订阅</span>
      <h1>邮件周报</h1>
      <p class="page-lede">每周一封，精选最近写的东西。可随时退订，不做任何打开率追踪。</p>
    </header>

    <div class="container weekly-body">
      <p v-if="resultText" class="weekly-result">{{ resultText }}</p>

      <form class="weekly-form" @submit.prevent="subscribe">
        <label for="weekly-email">邮箱</label>
        <div class="weekly-input-row">
          <input id="weekly-email" v-model="email" type="email" placeholder="you@example.com" autocomplete="email" />
          <button class="btn btn-primary" type="submit" :disabled="submitting">{{ submitting ? '提交中…' : '订阅' }}</button>
        </div>
        <p v-if="error" class="weekly-msg is-error">{{ error }}</p>
        <p v-else-if="message" class="weekly-msg">{{ message }}</p>
        <p class="weekly-note">订阅需要邮件确认（double opt-in），确认后才会收到。本站{{ site.name }}不发营销邮件。</p>
      </form>
    </div>
  </div>
</template>
