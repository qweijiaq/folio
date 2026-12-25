<script setup>
// 编辑器左侧设置栏：标题/摘要/类型/分类/合集/标签/附件/定时发布/文档归属等。
// 契约：form 是壳层的 reactive 表单引用，字段就地双向绑定；tagsUi 也是壳层
// reactive（保存时要 flush 输入框残留，故不能只放本组件内）；parentItems/
// seriesOptions 由壳层 load() 拉取（保持原请求时机），只读；新建合集通过
// series-created 事件交回壳层写入列表。collapsed/toggle 由壳层持有，因为
// editor-shell 的外层类名联动在壳层模板上。
import { computed, ref } from 'vue'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import { dateTimeShort } from '../../utils/format'
import Icon from '../../components/Icon.vue'
import SelectBox from '../../components/SelectBox.vue'
import AttachmentPanel from './AttachmentPanel.vue'
import SchedulePicker from '../../components/SchedulePicker.vue'
import { useRoute } from 'vue-router'
import ContentFields from './ContentFields.vue'
import { submitInline } from './shared'

const props = defineProps({
  form: { type: Object, required: true },
  isEdit: { type: Boolean, default: false },
  editingId: { type: Number, default: 0 },
  parentItems: { type: Array, default: () => [] },
  seriesOptions: { type: Array, default: () => [] },
  tagsUi: { type: Object, required: true },
  compact: Boolean,
  collapsed: { type: Boolean, default: false }
})
const emit = defineEmits(['toggle', 'series-created'])

const form = props.form
const route = useRoute()

const fields = ref(null)
const attachments = ref(null)
const seriesCreating = ref(false)
const seriesTitle = ref('')
const creatingSeries = ref(false)

const seriesSelectOptions = computed(() => [
  { value: null, label: '不属于合集' },
  ...props.seriesOptions.map((series) => ({ value: series.id, label: `${series.title}（${series.count}）` }))
])
const parentPrivate = computed(() => {
  if (form.kind !== 'doc' || !form.parentID) return false
  const byId = new Map(props.parentItems.map((item) => [Number(item.id), item]))
  let current = byId.get(Number(form.parentID))
  for (let i = 0; i < 20 && current; i += 1) {
    if (current.private) return true
    current = current.parentID ? byId.get(Number(current.parentID)) : null
  }
  return false
})
const advancedSummary = computed(() => {
  const tags = []
  if (form.seriesID) tags.push('合集')
  if (form.attachments?.length) tags.push(`${form.attachments.length} 附件`)
  if (form.publishAt) tags.push('定时')
  if (form.kind === 'article' && form.pinned) tags.push('置顶')
  if (form.private) tags.push('私密')
  if (form.searchHidden) tags.push('隐藏')
  if (form.openComment === false) tags.push('关评论')
  return tags
})

// createSeriesInline 在写作页快速创建系列。
async function createSeriesInline() {
  const title = seriesTitle.value.trim()
  if (!title || creatingSeries.value) return
  creatingSeries.value = true
  try {
    const data = await api.post('/series', { title, description: '' })
    emit('series-created', { ...data.series, count: 0 })
    form.seriesID = data.series.id
    seriesTitle.value = ''
    seriesCreating.value = false
    toast('合集已创建并选中')
  } catch (err) {
    toastError(err)
  } finally {
    creatingSeries.value = false
  }
}

defineExpose({ get uploading() { return attachments.value?.uploading }, get busy() { return seriesCreating.value || creatingSeries.value || fields.value?.busy || attachments.value?.busy } })
</script>

<template>
  <aside class="editor-fields" :class="{ collapsed }">
    <button class="editor-fields-toggle" type="button" @click="emit('toggle')" aria-controls="editor-settings" :aria-expanded="!collapsed">
      <Icon :name="compact ? 'settings' : collapsed ? 'chevronRight' : 'chevronLeft'" :size="15" />
      <span>{{ collapsed ? '展开设置' : '收起设置' }}</span>
    </button>
    <div v-if="!collapsed || compact" class="field editor-title-field">
      <label for="editor-title">标题</label>
      <input id="editor-title" v-model="form.title" class="title-input" maxlength="120" placeholder="给这篇内容一个名字" />
    </div>


    <div v-show="!collapsed" class="editor-settings" id="editor-settings">
    <ContentFields ref="fields" :form="form" :is-edit="isEdit" :editing-id="editingId" :parent-items="parentItems" :tags-ui="tagsUi" />
    <details class="disclosure-panel" :open="advancedSummary.length > 0 || route.query.attachments === '1'">
      <summary class="disclosure-summary">
        <span>更多发布与高级设置</span>
        <span v-if="advancedSummary.length" class="disclosure-badge">{{ advancedSummary.slice(0, 2).join(' · ') }}{{ advancedSummary.length > 2 ? ` +${advancedSummary.length - 2}` : '' }}</span>
        <Icon name="chevronDown" :size="14" class="disclosure-arrow" />
      </summary>
      <div class="disclosure-body">
        <div v-if="form.kind === 'article'" class="form-row form-row--aside series-fields">
          <div class="field">
            <div class="field-label-row">
              <label for="editor-series">所属合集 <span class="hint">可选</span></label>
              <button class="text-link" type="button" @click="seriesCreating = !seriesCreating">
                {{ seriesCreating ? '收起' : '+ 新建' }}
              </button>
            </div>
            <SelectBox id="editor-series" v-model="form.seriesID" :options="seriesSelectOptions" placeholder="不属于合集" />
            <div v-if="seriesCreating" class="inline-create">
              <input v-model="seriesTitle" maxlength="120" placeholder="新合集名称" @keydown.enter="submitInline($event, createSeriesInline)" />
              <button class="btn btn-ghost btn-sm" type="button" :disabled="creatingSeries" @click="createSeriesInline">
                {{ creatingSeries ? '创建中…' : '添加' }}
              </button>
            </div>
          </div>
          <div class="field field--narrow">
            <label for="editor-series-order">合集排序</label>
            <input id="editor-series-order" v-model.number="form.seriesOrder" class="input-short" type="number" min="0" :disabled="!form.seriesID" />
          </div>
        </div>

        <AttachmentPanel ref="attachments" :form="form" />

        <div class="field">
          <label for="editor-publish-at">定时发布 <span class="hint">可选</span></label>
          <SchedulePicker id="editor-publish-at" v-model="form.publishAt" />
          <p v-if="form.publishAt && form.status !== 'published'" class="hint">
            点击「{{ form.status === 'scheduled' ? '更新定时' : '定时发布' }}」后，内容会在 {{ dateTimeShort(form.publishAt) }} 自动公开。
          </p>
          <p v-else class="hint">留空则点击发布时立即公开。</p>
        </div>

        <template v-if="form.kind === 'doc'">
          <div class="form-row form-row--compact">
            <div class="field field--narrow">
              <label for="editor-sort">同级排序</label>
              <input id="editor-sort" v-model.number="form.sort" class="input-short" type="number" min="0" />
            </div>
          </div>
          <label class="checkbox">
            <input v-model="form.private" type="checkbox" />
            私密文档
          </label>
          <p v-if="form.private" class="hint">仅作者、超级管理员和原有授权范围内的读者可以查看。</p>
          <p v-else-if="parentPrivate" class="hint">上级文档是私密文档，这篇文档也会按私密处理。</p>
          <label class="checkbox">
            <input v-model="form.searchHidden" type="checkbox" />
            在搜索和文档列表中隐藏（仅作为目录节点）
          </label>
          <p v-if="form.searchHidden" class="hint">不会出现在全站搜索、AI 检索和公开文档列表里，但目录树和详情页仍然正常显示。</p>
        </template>
        <template v-else-if="form.kind === 'article'">
          <label class="checkbox">
            <input v-model="form.pinned" type="checkbox" />
            在列表中置顶
          </label>
        </template>

        <label class="checkbox">
          <input v-model="form.openComment" type="checkbox" />
          允许读者评论
        </label>
      </div>
    </details>

    <div class="editor-note">
      <Icon name="info" :size="15" />
      <span>正文图片可以直接粘贴、拖拽，或点工具栏的「图片」上传。</span>
    </div>
    </div>
  </aside>
</template>
