<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../../api/client'
import { toastError } from '../../stores/toast'
import { dateTimeShort } from '../../utils/format'
import { useGuardedAsync } from '../../composables/useRequest'
import EmptyState from '../../components/EmptyState.vue'
import Pagination from '../../components/Pagination.vue'

// AI 反馈后台面板：此前反馈只写不读，运营看不到「有用的回答到底有没有用」。
// 这里给出汇总卡（有用率 / 按 provider 分组）+ 只看有用/无用的筛选 + 分页，
// 每条默认折叠摘要，点开才显示完整问答（避免长回答把列表撑爆）。
const emit = defineEmits(['loaded'])

const { run: guardedRun } = useGuardedAsync()

const PAGE_SIZE = 10

const loading = ref(true)
const items = ref([])
const total = ref(0)
const page = ref(1)
// '' 全部 / 'true' 只看有用 / 'false' 只看无用
const helpfulFilter = ref('')
const summary = ref({ total: 0, helpful: 0, unhelpful: 0, helpfulRate: 0, byProvider: [] })
const expandedId = ref(0)

const filters = [
  { value: '', label: '全部' },
  { value: 'true', label: '只看有用' },
  { value: 'false', label: '只看无用' }
]

const helpfulRateText = computed(() => {
  const rate = Number(summary.value.helpfulRate) || 0
  const count = Number(summary.value.total) || 0
  if (!count) return '—'
  // 保留一位小数：0.5 → 50.0%，避免四舍五入把 99.6 说成 100。
  return `${(rate * 100).toFixed(1)}%`
})

const providerRows = computed(() => summary.value.byProvider || [])

function toggleExpand(id) {
  expandedId.value = expandedId.value === id ? 0 : id
}

async function load(target = page.value) {
  page.value = target
  const { stale, value, error } = await guardedRun(({ signal }) =>
    api.get(
      '/admin/ai-feedback',
      {
        page: target,
        pageSize: PAGE_SIZE,
        helpful: helpfulFilter.value || undefined
      },
      { signal }
    )
  )
  if (stale) return
  if (error) {
    toastError(error)
  } else {
    items.value = value.items || []
    total.value = value.total || 0
    summary.value = value.summary || { total: 0, helpful: 0, unhelpful: 0, helpfulRate: 0, byProvider: [] }
  }
  loading.value = false
  emit('loaded')
}

function setFilter(value) {
  if (helpfulFilter.value === value) return
  helpfulFilter.value = value
  expandedId.value = 0
  load(1)
}

function timeLabel(value) {
  return dateTimeShort(value)
}

onMounted(() => load(1))
</script>

<template>
  <div class="panel ai-feedback-panel">
    <header class="panel-head panel-head--row">
      <div>
        <h2>AI 反馈</h2>
        <p>读者对站内 AI 回答的评价。有用率持续偏低通常意味着检索语料或提示词需要调整。</p>
      </div>
      <div class="admin-actions">
        <button
          v-for="item in filters"
          :key="item.value || 'all'"
          class="tag"
          :class="{ 'tag--active': helpfulFilter === item.value }"
          type="button"
          @click="setFilter(item.value)"
        >
          {{ item.label }}
        </button>
      </div>
    </header>

    <div class="admin-stat-grid ai-feedback-summary">
      <div class="admin-stat">
        <span>有用率</span>
        <strong data-testid="helpful-rate">{{ helpfulRateText }}</strong>
      </div>
      <div class="admin-stat">
        <span>反馈总数</span>
        <strong data-testid="total-count">{{ summary.total }}</strong>
      </div>
      <div class="admin-stat">
        <span>有用 / 无用</span>
        <strong data-testid="split-count">{{ summary.helpful }} <small>/ {{ summary.unhelpful }}</small></strong>
      </div>
    </div>

    <p v-if="providerRows.length" class="ai-feedback-providers">
      <span v-for="row in providerRows" :key="row.provider" class="tag">
        {{ row.provider || '未知' }} · {{ row.total }} 条（有用 {{ row.helpful }}）
      </span>
    </p>

    <p v-if="loading" class="muted loading-line">正在加载反馈…</p>
    <EmptyState
      v-else-if="!items.length"
      icon="message"
      title="还没有反馈"
      :description="helpfulFilter ? '这个筛选条件下没有反馈，切换到「全部」看看。' : '读者使用站内 AI 问答后点「有帮助 / 没帮助」，反馈会出现在这里。'"
    />
    <div v-else class="ai-feedback-list">
      <article
        v-for="item in items"
        :key="item.id"
        class="ai-feedback-item"
        :class="{ 'ai-feedback-item--open': expandedId === item.id }"
      >
        <header class="ai-feedback-item-head">
          <span class="badge" :class="item.helpful ? 'badge-live' : 'badge-draft'">
            {{ item.helpful ? '有用' : '无用' }}
          </span>
          <span class="ai-feedback-user">@{{ item.username || `用户#${item.userID}` }}</span>
          <span class="ai-feedback-model">{{ item.provider }} · {{ item.model }}</span>
          <span class="ai-feedback-time">{{ timeLabel(item.createdAt) }}</span>
          <button class="text-link" type="button" @click="toggleExpand(item.id)">
            {{ expandedId === item.id ? '收起' : '展开全文' }}
          </button>
        </header>
        <p class="ai-feedback-question">
          {{ expandedId === item.id ? item.question : item.questionExcerpt || item.question }}
        </p>
        <p v-if="expandedId === item.id" class="ai-feedback-answer">
          {{ item.answer }}
        </p>
      </article>
    </div>

    <div v-if="total > PAGE_SIZE" class="ai-feedback-pager">
      <span>{{ page }} / {{ Math.max(1, Math.ceil(total / PAGE_SIZE)) }} · 共 {{ total }} 条</span>
      <Pagination :page="page" :total="total" :page-size="PAGE_SIZE" @change="load" />
    </div>
  </div>
</template>

<style scoped>
.ai-feedback-summary {
  margin-bottom: 18px;
}

.ai-feedback-providers {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 18px;
}

.ai-feedback-list {
  display: flex;
  flex-direction: column;
  gap: 0;
}

.ai-feedback-item {
  padding: 14px 0;
  border-bottom: var(--line-width) dashed var(--line);
}

.ai-feedback-item-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  margin-bottom: 8px;
  font-size: 12px;
  color: var(--ink-faint);
}

.ai-feedback-model {
  font-variant-numeric: tabular-nums;
}

.ai-feedback-user {
  color: var(--ink-soft);
}

.ai-feedback-question {
  margin: 0;
  font-size: 14px;
  line-height: 1.7;
  overflow-wrap: anywhere;
}

.ai-feedback-answer {
  margin: 10px 0 0;
  padding: 10px 12px;
  border-left: 2px solid var(--line-strong);
  color: var(--ink-soft);
  font-size: 13px;
  line-height: 1.75;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.ai-feedback-pager {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 12px;
  margin-top: 18px;
  color: var(--ink-faint);
  font-size: 12px;
}

.ai-feedback-pager :deep(.pagination) {
  margin-top: 0;
}
</style>
