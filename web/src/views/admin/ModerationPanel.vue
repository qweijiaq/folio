<script setup>
import { nextTick, onMounted, ref, computed, watch } from 'vue'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import { guardBusy } from '../../composables/useRequest'
import Pagination from '../../components/Pagination.vue'

// 审核队列：留言墙 / 勘误 / 提问箱 / 合集四块。只做审核动作，不涉创作。
//
// 第 13 条：旧实现四个队列都写死 pageSize=50、不读 total、无状态筛选、无批量——
// 第 51 条之后的待审内容在后台永久不可见，而且不报错。现在每个队列独立分页 + 状态筛选。
// 第 20 条：勘误只显示「文章 #id」，无法核对就要标「已修复」，这里补标题与链接。
// 第 12 条前端：驳回可填理由；两类驳回都走同一个内联输入，不再静默拒绝。
const emit = defineEmits(['loaded'])

const activeTab = ref('shouts')
const loading = ref(true)
const busy = ref(false)
const PAGE_SIZE = 20

const tabs = [
  { key: 'shouts', label: '留言墙' },
  { key: 'errata', label: '勘误' },
  { key: 'questions', label: '提问箱' },
  { key: 'collections', label: '合集' }
]

// 每个队列的默认统计口径（待处理）。
const statusOptions = {
  shouts: [
    { value: 'pending', label: '待审' },
    { value: 'approved', label: '已通过' },
    { value: 'rejected', label: '已拒绝' },
    { value: '', label: '全部' }
  ],
  errata: [
    { value: 'open', label: '待处理' },
    { value: 'fixed', label: '已修复' },
    { value: 'rejected', label: '已忽略' },
    { value: '', label: '全部' }
  ],
  questions: [
    { value: 'pending', label: '待回答' },
    { value: 'answered', label: '已回答' },
    { value: 'rejected', label: '已拒绝' },
    { value: '', label: '全部' }
  ],
  collections: [
    { value: 'pending', label: '待审' },
    { value: 'approved', label: '已通过' },
    { value: 'rejected', label: '已拒绝' },
    { value: '', label: '全部' }
  ]
}

const defaultStatus = { shouts: 'pending', errata: 'open', questions: 'pending', collections: 'pending' }

const queues = ref({
  shouts: { items: [], total: 0, page: 1, status: 'pending' },
  errata: { items: [], total: 0, page: 1, status: 'open' },
  questions: { items: [], total: 0, page: 1, status: 'pending' },
  collections: { items: [], total: 0, page: 1, status: 'pending' }
})

const current = computed(() => queues.value[activeTab.value])
const selected = ref(new Set())
const selectedCount = computed(() => selected.value.size)

// 待审角标取四个队列「待处理」口径的总数，与各自默认筛选一致。
const pendingTotal = ref(0)

async function loadQueue(key, { keepPage = false } = {}) {
  const queue = queues.value[key]
  if (!keepPage) queue.page = 1
  loading.value = true
  try {
    const data = await api.get(`/admin/moderation/${key}`, {
      status: queue.status || undefined,
      page: queue.page,
      pageSize: PAGE_SIZE
    })
    queue.items = data.items || []
    queue.total = data.total || 0
    selected.value = new Set()
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
}

async function loadPendingCounts() {
  // 角标用「待处理」口径各取 total，一次并发；失败不阻塞主列表。
  try {
    const results = await Promise.all(
      tabs.map((t) =>
        api
          .get(`/admin/moderation/${t.key}`, { status: defaultStatus[t.key], page: 1, pageSize: 1 })
          .then((data) => data.total || 0)
          .catch(() => 0)
      )
    )
    pendingTotal.value = results.reduce((sum, n) => sum + n, 0)
  } catch {
    pendingTotal.value = 0
  }
}

async function loadAll() {
  await Promise.all([loadQueue(activeTab.value), loadPendingCounts()])
  emit('loaded')
}

async function switchTab(key) {
  activeTab.value = key
  await loadQueue(key)
}

async function setStatus(value) {
  const queue = queues.value[activeTab.value]
  if (queue.status === value) return
  queue.status = value
  await loadQueue(activeTab.value)
}

async function changePage(value) {
  queues.value[activeTab.value].page = value
  await loadQueue(activeTab.value, { keepPage: true })
}

function toggleSelect(id) {
  const next = new Set(selected.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  selected.value = next
}

function toggleSelectAll() {
  const queue = current.value
  if (selected.value.size === queue.items.length) {
    selected.value = new Set()
    return
  }
  selected.value = new Set(queue.items.map((item) => item.id))
}

// 驳回理由：内联输入，提交后写在队列条目上，便于事后核对。
const rejectTarget = ref(null) // { key, ids: [] }
const rejectReason = ref('')
let rejectInput = null

async function askReject(ids) {
  rejectTarget.value = { key: activeTab.value, ids }
  rejectReason.value = ''
  await nextTick()
  rejectInput?.focus()
}

function cancelReject() {
  rejectTarget.value = null
  rejectReason.value = ''
}

// 各队列的驳回/处理路径与动作名（批量逐个调用，便于统一反馈）。
const actions = {
  shouts: { approve: 'approve', reject: 'reject' },
  errata: { approve: 'fix', reject: 'reject' },
  collections: { approve: 'approve', reject: 'reject' },
  questions: { approve: 'answer', reject: 'reject' }
}

async function postAction(key, id, action, body) {
  if (key === 'questions' && action === 'answer') {
    // 提问没有批量通过语义：单条走回答；批量「通过」对提问不开放。
    return api.post(`/admin/moderation/questions/${id}/answer`, body)
  }
  return api.post(`/admin/moderation/${key}/${id}/${action}`, body)
}

// 批量处理：逐条串行调用；单条失败不中断，最后汇总成功/失败数。
async function runBulk(action, ids, extra = {}) {
  if (!ids.length) return
  await guardBusy(busy, async () => {
    let ok = 0
    let failed = 0
    for (const id of ids) {
      try {
        await postAction(activeTab.value, id, action, extra)
        ok += 1
      } catch {
        failed += 1
      }
    }
    if (failed) toast(`成功 ${ok} 条，失败 ${failed} 条`, 'error')
    else toast(`已处理 ${ok} 条`)
    cancelReject()
    await loadQueue(activeTab.value, { keepPage: true })
    await loadPendingCounts()
    emit('loaded')
  })
}

// 单条快捷动作（与批量共用同一套路径）。
function act(key, id, action) {
  return guardBusy(busy, async () => {
    try {
      await postAction(key, id, action)
      toast('操作成功')
      await loadQueue(key, { keepPage: true })
      await loadPendingCounts()
      emit('loaded')
    } catch (err) {
      toastError(err)
    }
  })
}

// 回答用内联回复框而不是 window.prompt：支持 Markdown 换行，移动端不被拦截。
const answeringId = ref(0)
const answerDraft = ref('')
let answerInput = null

function setAnswerInput(el) {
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
      cancelAnswer()
      toast('已回答并公开')
      await loadQueue('questions', { keepPage: true })
      await loadPendingCounts()
      emit('loaded')
    } catch (err) {
      toastError(err)
    }
  })
}

// 勘误队列补文章标题：按 documentID 批量取一次，失败回退显示 id。
const errataTitles = ref({})
async function loadErrataTitles(items) {
  const ids = [...new Set(items.map((item) => item.documentID).filter(Boolean))]
  const missing = ids.filter((id) => !(id in errataTitles.value))
  if (!missing.length) return
  const results = await Promise.all(
    missing.map((id) =>
      api
        .get(`/docs/${id}`)
        .then((data) => [id, { title: data.doc?.title || '', kind: data.doc?.kind || 'article' }])
        .catch(() => [id, { title: '', kind: 'article' }])
    )
  )
  const next = { ...errataTitles.value }
  for (const [id, meta] of results) next[id] = meta
  errataTitles.value = next
}

function errataLink(item) {
  const meta = errataTitles.value[item.documentID]
  if (!meta?.title) return ''
  return meta.kind === 'doc' ? `/docs/${item.documentID}` : `/articles/${item.documentID}`
}

watch(
  () => [activeTab.value, current.value.items],
  () => {
    if (activeTab.value === 'errata' && current.value.items.length) {
      loadErrataTitles(current.value.items)
    }
  },
  { immediate: true }
)

const statusLabel = (status) =>
  ({ pending: '待审', approved: '已通过', rejected: '已拒绝', open: '待处理', fixed: '已修复', answered: '已回答' })[status] || status

onMounted(loadAll)
</script>

<template>
  <section class="admin-panel">
    <header class="panel-head">
      <h2>审核队列</h2>
      <span v-if="pendingTotal" class="badge badge-draft">{{ pendingTotal }} 项待处理</span>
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
        @click="switchTab(t.key)"
      >
        {{ t.label }}
      </button>
    </div>

    <div class="moderation-filters">
      <div class="folder-chips">
        <button
          v-for="opt in statusOptions[activeTab]"
          :key="opt.value"
          type="button"
          class="tag"
          :class="{ 'tag--active': current.status === opt.value }"
          @click="setStatus(opt.value)"
        >
          {{ opt.label }}
        </button>
      </div>
      <span class="hint">共 {{ current.total }} 条</span>
    </div>

    <!-- 批量条：仅当有选中时出现，避免常驻占位。 -->
    <div v-if="selectedCount && activeTab !== 'questions'" class="moderation-bulk">
      <span>已选 {{ selectedCount }} 条</span>
      <button type="button" class="btn btn-sm btn-primary" :disabled="busy" @click="runBulk(activeTab === 'errata' ? 'fix' : 'approve', [...selected])">
        {{ activeTab === 'errata' ? '标记已修复' : '通过' }}
      </button>
      <button type="button" class="btn btn-sm" :disabled="busy" @click="askReject([...selected])">拒绝</button>
      <button type="button" class="text-link" @click="selected.value = new Set()">取消选择</button>
    </div>

    <div v-if="loading" class="panel-empty">正在加载…</div>

    <template v-else>
      <!-- 全选 -->
      <label v-if="current.items.length && activeTab !== 'questions'" class="moderation-select-all">
        <input
          type="checkbox"
          :checked="selectedCount === current.items.length && current.items.length > 0"
          @change="toggleSelectAll"
        />
        全选本页
      </label>

      <div class="moderation-list">
        <p v-if="!current.items.length" class="panel-empty">这一筛选下没有内容</p>

        <!-- 留言 -->
        <template v-if="activeTab === 'shouts'">
          <article v-for="item in current.items" :key="item.id" class="moderation-item">
            <div class="moderation-meta">
              <label class="moderation-check">
                <input type="checkbox" :checked="selected.has(item.id)" @change="toggleSelect(item.id)" />
              </label>
              <span>{{ item.user?.nickname || item.user?.username || '访客' }}</span>
              <span class="moderation-status" :data-status="item.status">{{ statusLabel(item.status) }}</span>
            </div>
            <p class="moderation-content">{{ item.content }}</p>
            <p v-if="item.reason" class="moderation-excerpt">驳回理由：{{ item.reason }}</p>
            <div v-if="item.status === 'pending'" class="moderation-actions">
              <button type="button" class="btn btn-sm btn-primary" :disabled="busy" @click="act('shouts', item.id, 'approve')">通过</button>
              <button type="button" class="btn btn-sm" :disabled="busy" @click="askReject([item.id])">拒绝</button>
            </div>
          </article>
        </template>

        <!-- 勘误 -->
        <template v-else-if="activeTab === 'errata'">
          <article v-for="item in current.items" :key="item.id" class="moderation-item">
            <div class="moderation-meta">
              <label class="moderation-check">
                <input type="checkbox" :checked="selected.has(item.id)" @change="toggleSelect(item.id)" />
              </label>
              <template v-if="errataLink(item)">
                <a :href="errataLink(item)" target="_blank" rel="noopener" class="moderation-doc-link">
                  《{{ errataTitles[item.documentID]?.title }}》
                </a>
              </template>
              <span v-else>文章 #{{ item.documentID }}</span>
              <span class="moderation-status" :data-status="item.status">{{ statusLabel(item.status) }}</span>
            </div>
            <p v-if="item.excerpt" class="moderation-excerpt">「{{ item.excerpt }}」</p>
            <p class="moderation-content">{{ item.content }}</p>
            <p v-if="item.reason" class="moderation-excerpt">驳回理由：{{ item.reason }}</p>
            <div v-if="item.status === 'open'" class="moderation-actions">
              <button type="button" class="btn btn-sm btn-primary" :disabled="busy" @click="act('errata', item.id, 'fix')">标记已修复</button>
              <button type="button" class="btn btn-sm" :disabled="busy" @click="askReject([item.id])">忽略</button>
            </div>
          </article>
        </template>

        <!-- 提问 -->
        <template v-else-if="activeTab === 'questions'">
          <article v-for="item in current.items" :key="item.id" class="moderation-item">
            <div class="moderation-meta">
              <span>{{ item.anonymous ? '匿名' : item.user?.nickname || '用户' }}</span>
              <span class="moderation-status" :data-status="item.status">{{ statusLabel(item.status) }}</span>
            </div>
            <p class="moderation-content">{{ item.content }}</p>
            <p v-if="item.answer" class="moderation-answer">答：{{ item.answer }}</p>
            <p v-if="item.reason" class="moderation-excerpt">驳回理由：{{ item.reason }}</p>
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
              <button type="button" class="btn btn-sm" :disabled="busy" @click="askReject([item.id])">拒绝</button>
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
        </template>

        <!-- 合集 -->
        <template v-else>
          <article v-for="item in current.items" :key="item.id" class="moderation-item">
            <div class="moderation-meta">
              <label class="moderation-check">
                <input type="checkbox" :checked="selected.has(item.id)" @change="toggleSelect(item.id)" />
              </label>
              <span>{{ item.owner?.nickname || item.owner?.username || '用户' }} · {{ item.itemCount }} 项</span>
              <span class="moderation-status" :data-status="item.status">{{ statusLabel(item.status) }}</span>
            </div>
            <p class="moderation-content">{{ item.title }}</p>
            <p v-if="item.description" class="moderation-answer">{{ item.description }}</p>
            <p v-if="item.reason" class="moderation-excerpt">驳回理由：{{ item.reason }}</p>
            <div class="moderation-actions">
              <a class="btn btn-ghost btn-sm" :href="`/collections/${item.id}`" target="_blank" rel="noopener">预览</a>
              <button v-if="item.status === 'pending'" type="button" class="btn btn-sm btn-primary" :disabled="busy" @click="act('collections', item.id, 'approve')">通过</button>
              <button v-if="item.status === 'pending'" type="button" class="btn btn-sm" :disabled="busy" @click="askReject([item.id])">拒绝</button>
            </div>
          </article>
        </template>
      </div>

      <Pagination
        v-if="current.total > PAGE_SIZE"
        :page="current.page"
        :total="current.total"
        :page-size="PAGE_SIZE"
        @change="changePage"
      />
    </template>

    <!-- 驳回理由输入：单独浮在底部，避免打断列表滚动。 -->
    <form v-if="rejectTarget" class="field moderation-reply moderation-reject" @submit.prevent="runBulk('reject', rejectTarget.ids, { reason: rejectReason.trim() })">
      <label for="moderation-reject-reason">
        驳回理由（{{ rejectTarget.ids.length }} 条，将随通知发给作者，可留空）
      </label>
      <textarea
        id="moderation-reject-reason"
        ref="rejectInput"
        v-model="rejectReason"
        rows="2"
        maxlength="200"
        placeholder="例如：内容与站点主题无关"
      ></textarea>
      <div class="form-actions">
        <button type="button" class="btn btn-sm" :disabled="busy" @click="cancelReject">取消</button>
        <button type="submit" class="btn btn-sm" :disabled="busy">确认驳回</button>
      </div>
    </form>
  </section>
</template>
