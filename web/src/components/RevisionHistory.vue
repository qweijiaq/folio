<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../api/client'
import { confirmDialog } from '../stores/confirm'
import { toast, toastError } from '../stores/toast'
import { useGuardedAsync } from '../composables/useRequest'
import { useModal } from '../composables/useModal'
import MarkdownView from './MarkdownView.vue'
import Icon from './Icon.vue'
import { buildLineDiff } from '../utils/diff'
import { timeAgo } from '../utils/format'

const props = defineProps({
  docId: { type: [Number, String], required: true }
})
const emit = defineEmits(['close', 'restored'])

const panel = ref(null)
// 挂载即开：Esc/滚动锁/焦点统一由 useModal 接管
useModal(ref(true), { containerRef: panel, onClose: () => emit('close') })

const revisions = ref([])
const selected = ref(null)
const detail = useGuardedAsync()
const currentDoc = ref(null)
const view = ref('diff')
const loading = ref(true)
const loadingDetail = ref(false)
const restoring = ref(false)
const diff = computed(() => buildLineDiff(selected.value?.content || '', currentDoc.value?.content || ''))

// formatTime 格式化修订时间。
function formatTime(value) {
  // 展示口径由「M月D日 HH:MM」改为相对时间（审计低12），超 30 天回落 shortDate。
  return timeAgo(value)
}

// load 加载文档的历史版本列表。
async function load() {
  loading.value = true
  try {
    const [data, edit] = await Promise.all([
      api.get(`/docs/${props.docId}/revisions`),
      api.get(`/docs/${props.docId}/edit`)
    ])
    revisions.value = data.items || []
    currentDoc.value = edit.doc || null
    if (revisions.value.length) await selectRevision(revisions.value[0])
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
}

// selectRevision 加载并预览选中的历史版本。
async function selectRevision(item) {
  loadingDetail.value = true
  const { stale, value, error } = await detail.run(({ signal }) =>
    api.get(`/docs/${props.docId}/revisions/${item.id}`, {}, { signal })
  )
  if (stale) return
  loadingDetail.value = false
  if (error) return toastError(error)
  selected.value = value.revision
}

// restore 将文档恢复到选中版本。
async function restore() {
  if (!selected.value || restoring.value || loadingDetail.value) return
  if (!(await confirmDialog({ title: '恢复历史版本', message: '恢复到这一版？当前内容会先保存为一条历史版本。', confirmText: '恢复' }))) return
  restoring.value = true
  try {
    const data = await api.post(`/docs/${props.docId}/revisions/${selected.value.id}/restore`)
    toast('已恢复历史版本')
    emit('restored', data.doc)
    emit('close')
  } catch (err) {
    toastError(err)
  } finally {
    restoring.value = false
  }
}

onMounted(load)
</script>

<template>
  <Teleport to="body">
    <Transition name="share-card" appear>
      <div class="revision-overlay" @mousedown.self="emit('close')">
        <section ref="panel" class="revision-panel history-panel" role="dialog" aria-modal="true" aria-label="历史版本" tabindex="-1">
          <header class="revision-head">
            <div>
              <span class="eyebrow">历史</span>
              <h2>版本记录</h2>
            </div>
            <button class="icon-btn" type="button" aria-label="关闭历史版本" @click="emit('close')">
              <Icon name="close" :size="18" />
            </button>
          </header>

          <p v-if="loading" class="muted loading-line">正在读取历史版本…</p>
          <div v-else-if="!revisions.length" class="empty-inline">还没有历史版本。每次编辑并保存后，旧内容会出现在这里。</div>
          <div v-else class="revision-body">
            <aside class="revision-list">
              <button
                v-for="item in revisions"
                :key="item.id"
                type="button"
                class="revision-item"
                :class="{ active: selected?.id === item.id }"
                @click="selectRevision(item)"
              >
                <strong>{{ item.title }}</strong>
                <span>{{ formatTime(item.createdAt) }} · {{ item.editorName || '未知' }}</span>
                <small>{{ item.excerpt }}</small>
              </button>
            </aside>

            <article class="revision-preview" :aria-busy="loadingDetail">
              <template v-if="loadingDetail && !selected">
                <p class="muted loading-line">正在读取这一版…</p>
              </template>
              <template v-else-if="selected">
                <header class="revision-preview-head">
                  <div>
                    <span class="badge">{{ selected.status === 'published' ? '已发布' : '草稿' }}</span>
                    <h3>{{ selected.title }}</h3>
                    <p>{{ formatTime(selected.createdAt) }} · {{ selected.editorName || '未知' }}</p>
                  </div>
                  <div class="revision-preview-actions">
                    <div class="revision-view-tabs" role="tablist" aria-label="版本查看方式">
                      <button
                        type="button"
                        role="tab"
                        :aria-selected="view === 'diff'"
                        :class="{ active: view === 'diff' }"
                        :disabled="!currentDoc"
                        @click="view = 'diff'"
                      >
                        与当前差异
                        <span class="revision-diff-stats">+{{ diff.stats.added }} −{{ diff.stats.removed }}</span>
                      </button>
                      <button type="button" role="tab" :aria-selected="view === 'preview'" :class="{ active: view === 'preview' }" @click="view = 'preview'">
                        预览
                      </button>
                    </div>
                    <button class="btn btn-primary btn-sm" type="button" :disabled="restoring || loadingDetail" @click="restore">
                      {{ restoring ? '恢复中…' : '恢复这一版' }}
                    </button>
                  </div>
                </header>
                <div v-if="view === 'diff' && currentDoc" class="revision-diff" role="region" aria-label="与当前内容的差异">
                  <p v-if="!diff.rows.length" class="empty-inline">这一版与当前内容没有差异。</p>
                  <div
                    v-for="(row, index) in diff.rows"
                    :key="index"
                    class="revision-diff-row"
                    :class="row.type"
                  >
                    <span class="revision-diff-sign">{{ row.type === 'added' ? '+' : row.type === 'removed' ? '−' : ' ' }}</span>
                    <span class="revision-diff-text">{{ row.text || ' ' }}</span>
                  </div>
                </div>
                <div v-else class="revision-content">
                  <MarkdownView :source="selected.content" />
                </div>
              </template>
            </article>
          </div>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>
