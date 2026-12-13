<script setup>
import { onMounted, reactive, ref } from 'vue'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import { confirmDialog } from '../../stores/confirm'
import { timeAgo, dateTimeShort } from '../../utils/format'
import { useGuardedAsync } from '../../composables/useRequest'
import EmptyState from '../../components/EmptyState.vue'
import Icon from '../../components/Icon.vue'

const emit = defineEmits(['loaded'])

const { run: guardedRun } = useGuardedAsync()

const loading = ref(true)
const notices = ref([])
const newNotice = reactive({ title: '', content: '', link: '' })
const creatingNotice = ref(false)

async function loadNotices() {
  const { stale, value, error } = await guardedRun(({ signal }) => api.get('/admin/notices', undefined, { signal }))
  if (stale) return
  if (error) toastError(error)
  else notices.value = value.items
  loading.value = false
  emit('loaded')
}

async function createNotice() {
  const title = newNotice.title.trim()
  const content = newNotice.content.trim()
  if (!title || !content) {
    toast('请填写公告标题和内容')
    return
  }
  creatingNotice.value = true
  try {
    await api.post('/admin/notices', { title, content, link: newNotice.link.trim() })
    newNotice.title = ''
    newNotice.content = ''
    newNotice.link = ''
    await loadNotices()
    toast('公告已发布')
  } catch (err) {
    toastError(err)
  } finally {
    creatingNotice.value = false
  }
}

async function removeNotice(notice) {
  if (!(await confirmDialog({ title: '删除公告', message: `删除公告「${notice.title}」？`, confirmText: '删除', danger: true }))) return
  try {
    await api.del(`/admin/notices/${notice.id}`)
    await loadNotices()
    toast('公告已删除')
  } catch (err) {
    toastError(err)
  }
}

onMounted(loadNotices)
</script>

<template>
  <div class="panel">
    <header class="panel-head">
      <h2>全站通知</h2>
      <p>公告会显示在所有用户的「消息 → 通知」顶部，并计入未读提醒。</p>
    </header>

    <form class="settings-form notice-form" @submit.prevent="createNotice">
      <div class="field">
        <label for="notice-title">标题</label>
        <input id="notice-title" v-model="newNotice.title" maxlength="80" placeholder="例如：站点维护通知" />
      </div>
      <div class="field">
        <label for="notice-content">内容</label>
        <textarea id="notice-content" v-model="newNotice.content" rows="3" maxlength="1000" placeholder="写清楚发生了什么、什么时候、需要读者做什么。"></textarea>
      </div>
      <div class="field">
        <label for="notice-link">链接 <span class="hint">可选</span></label>
        <input id="notice-link" v-model="newNotice.link" maxlength="255" placeholder="/articles 或 https://…" />
      </div>
      <div class="form-actions">
        <button class="btn btn-primary btn-sm" type="submit" :disabled="creatingNotice">
          {{ creatingNotice ? '发布中…' : '发布公告' }}
        </button>
      </div>
    </form>

    <p v-if="loading" class="muted loading-line">正在加载…</p>
    <EmptyState v-else-if="!notices.length" icon="bell" title="还没有全站通知" description="发布后，所有登录用户都会在通知页看到它。" />
    <div v-else class="notice-admin-list">
      <article v-for="notice in notices" :key="notice.id" class="notice-admin-item">
        <div>
          <strong>{{ notice.title }}</strong>
          <p>{{ notice.content }}</p>
          <span><time :datetime="notice.createdAt" :title="dateTimeShort(notice.createdAt)">{{ timeAgo(notice.createdAt) }}</time> · {{ notice.createdByName }}<template v-if="notice.link"> · {{ notice.link }}</template></span>
        </div>
        <button class="icon-btn danger" type="button" aria-label="删除公告" @click="removeNotice(notice)">
          <Icon name="trash" :size="16" />
        </button>
      </article>
    </div>
  </div>
</template>
