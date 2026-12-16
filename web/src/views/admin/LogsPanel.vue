<script setup>
import { onMounted, ref } from 'vue'
import { api } from '../../api/client'
import { toastError } from '../../stores/toast'
import { dateTimeShort, timeAgo } from '../../utils/format'
import { useGuardedAsync } from '../../composables/useRequest'
import EmptyState from '../../components/EmptyState.vue'
import Pagination from '../../components/Pagination.vue'
import SelectBox from '../../components/SelectBox.vue'

const emit = defineEmits(['loaded'])

const { run: guardedRun } = useGuardedAsync()

const loading = ref(true)
const logs = ref([])
const logTotal = ref(0)
const logPage = ref(1)
const logQuery = ref('')
// 动作筛选：后端 /admin/logs 已支持 action 参数，这里给一个常用动作下拉，
// 不必只靠关键词猜动作名。''选项在筛选发生前保持为空，加载时按当前页数据聚合补齐。
const logAction = ref('')
const actionOptions = ref([{ value: '', label: '全部动作' }])
const logPageSize = 30

// loadLogs 加载操作日志。
async function loadLogs(page = logPage.value) {
  logPage.value = page
  const { stale, value, error } = await guardedRun(({ signal }) =>
    api.get(
      '/admin/logs',
      {
        page,
        pageSize: logPageSize,
        q: logQuery.value.trim() || undefined,
        action: logAction.value || undefined
      },
      { signal }
    )
  )
  if (stale) return
  if (error) {
    toastError(error)
  } else {
    logs.value = value.items
    logTotal.value = value.total
    // 动作下拉的选项按当前数据补齐（不额外打接口）：出现过的动作都可选。
    const seen = new Map(actionOptions.value.map((opt) => [opt.value, opt]))
    for (const entry of value.items) {
      if (entry.action && !seen.has(entry.action)) {
        seen.set(entry.action, { value: entry.action, label: entry.action })
      }
    }
    if (seen.size > 1) actionOptions.value = [...seen.values()]
  }
  loading.value = false
  emit('loaded')
}

// searchLogs 按关键词筛选日志。
function searchLogs() {
  logPage.value = 1
  loadLogs(1)
}

// setAction 按操作类型筛选日志。
function setAction(value) {
  logAction.value = value
  searchLogs()
}

// logPages 生成日志分页列表。
function logPages() {
  return Math.max(1, Math.ceil(logTotal.value / logPageSize))
}

// targetLabel 返回日志目标对象的展示文案。
function targetLabel(type) {
  return {
    article: '文章', doc: '文档', user: '用户', category: '分类', image: '图片', site: '站点',
    series: '合集', project: '项目', moderation: '审核', media: '媒体', invite: '邀请'
  }[type] || type
}

// logTime 格式化日志时间。
function logTime(value) {
  return timeAgo(value)
}

onMounted(() => loadLogs(1))
</script>

<template>
  <div class="panel">
    <header class="panel-head panel-head--row">
      <div>
        <h2>操作日志</h2>
        <p>记录登录、内容、分类、图片、角色与站点设置等关键动作，按时间倒序排列。</p>
      </div>
      <div class="admin-log-filters">
        <SelectBox
          id="log-action"
          :model-value="logAction"
          :options="actionOptions"
          class="log-action-filter"
          @update:model-value="setAction"
        />
        <form class="admin-search" @submit.prevent="searchLogs">
          <input v-model="logQuery" type="search" placeholder="搜索用户、动作或详情" />
          <button class="btn btn-ghost btn-sm" type="submit">搜索</button>
        </form>
      </div>
    </header>

    <p v-if="loading" class="muted loading-line">正在加载…</p>
    <EmptyState v-else-if="!logs.length" icon="clock" title="还没有操作记录" description="登录或管理内容后，动作会记录在这里。" />
    <div v-else class="admin-table admin-logs-table">
      <div class="admin-table-head">
        <span>时间</span>
        <span>用户</span>
        <span>动作</span>
        <span>详情</span>
        <span>IP</span>
      </div>
      <div v-for="entry in logs" :key="entry.id" class="admin-table-row">
        <span class="log-time" data-label="时间" :title="dateTimeShort(entry.createdAt)">{{ logTime(entry.createdAt) }}</span>
        <span class="log-user" data-label="用户">@{{ entry.username || '匿名' }}</span>
        <span data-label="动作"><span class="badge">{{ entry.action }}</span></span>
        <span class="log-detail" data-label="详情">
          {{ entry.detail || '—' }}
          <span v-if="entry.targetType" class="log-target">
            {{ targetLabel(entry.targetType) }}#{{ entry.targetID }}
          </span>
        </span>
        <span class="log-ip" data-label="IP">{{ entry.ip || '—' }}</span>
      </div>
    </div>

    <div v-if="logTotal > logPageSize" class="log-pager">
      <span>{{ logPage }} / {{ logPages() }} · 共 {{ logTotal }} 条</span>
      <Pagination :page="logPage" :total="logTotal" :page-size="logPageSize" @change="loadLogs" />
    </div>
  </div>
</template>
