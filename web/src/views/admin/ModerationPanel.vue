<script setup>
import { nextTick, onMounted, ref, computed } from 'vue'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import { guardBusy } from '../../composables/useRequest'

// 审核队列：留言墙 / 勘误 / 提问箱 / 合集四块。只做审核动作，不涉创作。
// 每个动作走 POST，成功后本地更新状态并提示。
const emit = defineEmits(['loaded'])

const activeTab = ref('shouts')
const loading = ref(true)
const busy = ref(false)

const shouts = ref([])
const errata = ref([])
const questions = ref([])
const collections = ref([])

const tabs = [
  { key: 'shouts', label: '留言墙' },
  { key: 'errata', label: '勘误' },
  { key: 'questions', label: '提问箱' },
  { key: 'collections', label: '合集' }
]

const pendingCount = computed(
  () =>
    shouts.value.filter((s) => s.status === 'pending').length +
    errata.value.filter((e) => e.status === 'open').length +
    questions.value.filter((q) => q.status === 'pending').length +
    collections.value.filter((c) => c.status === 'pending').length
)

async function loadAll() {
  loading.value = true
  try {
    const [s, e, q, cols] = await Promise.all([
      api.get('/admin/moderation/shouts', { pageSize: 50 }),
      api.get('/admin/moderation/errata', { pageSize: 50 }),
      api.get('/admin/moderation/questions', { pageSize: 50 }),
      // 合集队列只列 pending：已过审/已拒绝的堆积在这里没有可做的动作。
      api.get('/admin/moderation/collections', { status: 'pending', pageSize: 50 })
    ])
    shouts.value = s.items || []
    errata.value = e.items || []
    questions.value = q.items || []
    collections.value = cols.items || []
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
    emit('loaded')
  }
}

async function act(path, after) {
  await guardBusy(busy, async () => {
    try {
      await api.post(path)
      toast('操作成功')
      after?.()
    } catch (err) {
      toastError(err)
    }
  })
}

function moderateShout(item, action) {
  act(`/admin/moderation/shouts/${item.id}/${action}`, () => {
    item.status = action === 'approve' ? 'approved' : 'rejected'
  })
}

function moderateErratum(item, action) {
  act(`/admin/moderation/errata/${item.id}/${action}`, () => {
    item.status = action === 'fix' ? 'fixed' : 'rejected'
  })
}

// 回答用内联回复框而不是 window.prompt：系统弹窗不可取消样式、不能带 Markdown 换行，
// 在移动端还会被浏览器拦截。展开/收起只切 answeringId，草稿留在 answerDraft 里。
const answeringId = ref(0)
const answerDraft = ref('')
let answerInput = null

function setAnswerInput(el) {
  // 回复框在 v-for 里，字符串 ref 会被收集成数组；用函数 ref 只留当前那个元素。
  answerInput = el || null
}

async function openAnswer(item) {
  answeringId.value = item.id
  answerDraft.value = item.answer || ''
  await nextTick()
  answerInput?.focus()
}

function cancelAnswer() {
  answeringId.value = 0
  answerDraft.value = ''
}

async function submitAnswer(item) {
  const text = answerDraft.value.trim()
  if (!text) return
  await guardBusy(busy, async () => {
    try {
      await api.post(`/admin/moderation/questions/${item.id}/answer`, { answer: text, public: true })
      item.answer = text
      item.status = 'answered'
      cancelAnswer()
      toast('已回答并公开')
    } catch (err) {
      toastError(err)
    }
  })
}

function rejectQuestion(item) {
  act(`/admin/moderation/questions/${item.id}/reject`, () => {
    item.status = 'rejected'
  })
}

// 合集审核与留言墙同构：approve 通过后进公开列表，reject 保持只在作者侧可见。
function moderateCollection(item, action) {
  act(`/admin/moderation/collections/${item.id}/${action}`, () => {
    item.status = action === 'approve' ? 'approved' : 'rejected'
  })
}

onMounted(loadAll)
</script>

<template>
  <section class="admin-panel">
    <header class="panel-head">
      <h2>审核队列</h2>
      <span v-if="pendingCount" class="badge badge-draft">{{ pendingCount }} 项待审</span>
    </header>

    <div class="moderation-tabs" role="tablist">
      <button
        v-for="t in tabs"
        :key="t.key"
        type="button"
        class="moderation-tab"
        :class="{ 'is-active': activeTab === t.key }"
        role="tab"
        :aria-selected="activeTab === t.key"
        @click="activeTab = t.key"
      >
        {{ t.label }}
      </button>
    </div>

    <div v-if="loading" class="panel-empty">正在加载…</div>

    <template v-else>
      <!-- 留言 -->
      <div v-if="activeTab === 'shouts'" class="moderation-list">
        <p v-if="!shouts.length" class="panel-empty">暂无留言</p>
        <article v-for="item in shouts" :key="item.id" class="moderation-item">
          <div class="moderation-meta">
            <span>{{ item.user?.nickname || item.user?.username || '访客' }}</span>
            <span class="moderation-status" :data-status="item.status">{{ item.status }}</span>
          </div>
          <p class="moderation-content">{{ item.content }}</p>
          <div v-if="item.status === 'pending'" class="moderation-actions">
            <button type="button" class="btn btn-sm btn-primary" :disabled="busy" @click="moderateShout(item, 'approve')">通过</button>
            <button type="button" class="btn btn-sm" :disabled="busy" @click="moderateShout(item, 'reject')">拒绝</button>
          </div>
        </article>
      </div>

      <!-- 勘误 -->
      <div v-else-if="activeTab === 'errata'" class="moderation-list">
        <p v-if="!errata.length" class="panel-empty">暂无勘误</p>
        <article v-for="item in errata" :key="item.id" class="moderation-item">
          <div class="moderation-meta">
            <span>文章 #{{ item.documentID }}</span>
            <span class="moderation-status" :data-status="item.status">{{ item.status }}</span>
          </div>
          <p v-if="item.excerpt" class="moderation-excerpt">「{{ item.excerpt }}」</p>
          <p class="moderation-content">{{ item.content }}</p>
          <div v-if="item.status === 'open'" class="moderation-actions">
            <button type="button" class="btn btn-sm btn-primary" :disabled="busy" @click="moderateErratum(item, 'fix')">标记已修复</button>
            <button type="button" class="btn btn-sm" :disabled="busy" @click="moderateErratum(item, 'reject')">忽略</button>
          </div>
        </article>
      </div>

      <!-- 提问 -->
      <div v-else-if="activeTab === 'questions'" class="moderation-list">
        <p v-if="!questions.length" class="panel-empty">暂无提问</p>
        <article v-for="item in questions" :key="item.id" class="moderation-item">
          <div class="moderation-meta">
            <span>{{ item.anonymous ? '匿名' : item.user?.nickname || '用户' }}</span>
            <span class="moderation-status" :data-status="item.status">{{ item.status }}</span>
          </div>
          <p class="moderation-content">{{ item.content }}</p>
          <p v-if="item.answer" class="moderation-answer">答：{{ item.answer }}</p>
          <div v-if="item.status === 'pending'" class="moderation-actions">
            <button
              type="button"
              class="btn btn-sm btn-primary"
              :disabled="busy"
              :aria-expanded="answeringId === item.id"
              @click="answeringId === item.id ? cancelAnswer() : openAnswer(item)"
            >
              {{ answeringId === item.id ? '收起回复框' : '回复' }}
            </button>
            <button type="button" class="btn btn-sm" :disabled="busy" @click="rejectQuestion(item)">拒绝</button>
          </div>
          <form v-if="answeringId === item.id" class="field moderation-reply" @submit.prevent="submitAnswer(item)">
            <label :for="`answer-${item.id}`">回答内容（支持 Markdown，公开后读者可见）</label>
            <textarea
              :id="`answer-${item.id}`"
              :ref="setAnswerInput"
              v-model="answerDraft"
              rows="4"
              maxlength="5000"
              placeholder="写下你的回答…"
            ></textarea>
            <div class="form-actions">
              <button type="button" class="btn btn-sm" :disabled="busy" @click="cancelAnswer">取消</button>
              <button type="submit" class="btn btn-sm btn-primary" :disabled="busy || !answerDraft.trim()">回答并公开</button>
            </div>
          </form>
        </article>
      </div>

      <!-- 合集：读者建的公开策展默认 pending，过审后才进 /collections 列表 -->
      <div v-else class="moderation-list">
        <p v-if="!collections.length" class="panel-empty">暂无待审合集</p>
        <article v-for="item in collections" :key="item.id" class="moderation-item">
          <div class="moderation-meta">
            <span>{{ item.owner?.nickname || item.owner?.username || '用户' }} · {{ item.itemCount }} 项</span>
            <span class="moderation-status" :data-status="item.status">{{ item.status }}</span>
          </div>
          <p class="moderation-content">{{ item.title }}</p>
          <p v-if="item.description" class="moderation-answer">{{ item.description }}</p>
          <div class="moderation-actions">
            <a class="btn btn-ghost btn-sm" :href="`/collections/${item.id}`" target="_blank" rel="noopener">预览</a>
            <button v-if="item.status === 'pending'" type="button" class="btn btn-sm btn-primary" :disabled="busy" @click="moderateCollection(item, 'approve')">通过</button>
            <button v-if="item.status === 'pending'" type="button" class="btn btn-sm" :disabled="busy" @click="moderateCollection(item, 'reject')">拒绝</button>
          </div>
        </article>
      </div>
    </template>
  </section>
</template>
