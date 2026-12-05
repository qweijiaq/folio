<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import { site } from '../stores/site'
import { usePageMeta } from '../composables/usePageMeta'
import '../styles/pages/showcase-tools.css'

usePageMeta(() => ({ title: '邮件周报', description: '订阅每周精选文章。', noindex: true }))

const route = useRoute()
const router = useRouter()
const email = ref('')
const submitting = ref(false)
const message = ref('')
const error = ref('')

// 邮件里的链接都是 /weekly?token=…（确认）与 /weekly?token=…&action=unsubscribe（退订）。
// 确认地址由后端 302 回 /weekly?status=confirmed|invalid，前端只负责渲染结果；
// 退订没有 GET 入口，这里带 token 调 POST /api/weekly/unsubscribe。
const token = computed(() => String(route.query.token || '').trim())
const action = computed(() => String(route.query.action || '').trim())
const isUnsubscribe = computed(() => action.value === 'unsubscribe')
// 来自后端 302 的结果态；退订成功后本地也写同一份 query，保证刷新后仍然是结果页。
const status = computed(() => String(route.query.status || ''))

const confirming = computed(() => Boolean(token.value) && !isUnsubscribe.value && !status.value)

const resultText = computed(() => {
  if (status.value === 'confirmed') return '订阅已确认，下周开始你会收到第一封。'
  if (status.value === 'invalid') return '链接无效或已过期，请在下方重新订阅。'
  if (status.value === 'unsubscribed') return '已退订，之后不会再收到周报。'
  if (status.value === 'unsubscribe-failed') return '退订链接无效或已过期。'
  return ''
})

const resultFailed = computed(() => status.value === 'invalid' || status.value === 'unsubscribe-failed')

onMounted(() => {
  if (isUnsubscribe.value && token.value) {
    unsubscribe()
    return
  }
  if (token.value && !status.value) confirm()
})

// 确认接口是 GET + 302 回 /weekly?status=confirmed|invalid 的服务端路由：
// fetch 会跟随这次跳转，结果就落在最终 URL 的 status 上，前端照抄即可，
// 不自己判定成功（否则假 token 也会显示成功）。
async function confirm() {
  let next = 'invalid'
  try {
    const res = await fetch('/api/weekly/confirm?token=' + encodeURIComponent(token.value), {
      redirect: 'follow',
      credentials: 'same-origin'
    })
    if (new URL(res.url, window.location.origin).searchParams.get('status') === 'confirmed') {
      next = 'confirmed'
    }
  } catch {
    next = 'invalid'
  }
  router.replace({ path: '/weekly', query: { status: next } })
}

// 退订没有 GET 入口，只能带 token POST；成功后用结果态 query 覆盖掉 token，
// 刷新不会重复退订（接口本身也是幂等更新）。
async function unsubscribe() {
  let next = 'unsubscribed'
  try {
    await api.post('/weekly/unsubscribe', { token: token.value })
  } catch {
    next = 'unsubscribe-failed'
  }
  router.replace({ path: '/weekly', query: { status: next } })
}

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
      <p v-if="confirming" class="weekly-result">正在确认订阅…</p>
      <p v-else-if="resultText" class="weekly-result" :class="{ 'is-error': resultFailed }">{{ resultText }}</p>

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
