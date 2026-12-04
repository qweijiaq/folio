<script setup>
import { computed, ref } from 'vue'
import { useModal } from '../composables/useModal'
import { site } from '../stores/site'
import Icon from './Icon.vue'

// 功能解剖抽屉：回答「这个功能到底怎么实现的」。内容来自 /api/site/features 的
// impl 字段（可为空）；空字段不渲染该行，天然支持只写了一半的条目。
const props = defineProps({
  feature: { type: Object, required: true }
})
const emit = defineEmits(['close'])

const panel = ref(null)
useModal(ref(true), { containerRef: panel, onClose: () => emit('close') })

const impl = computed(() => props.feature?.impl || {})

// sourceURL 由前端用站点 owner.github 拼，后端不写死仓库地址。
const sourceURL = computed(() => {
  const base = (site.owner?.github || '').replace(/\/$/, '')
  const path = impl.value.sourcePath || impl.value.component
  if (!base || !path) return ''
  return `${base}/blob/main/${path}`
})

const rows = computed(() => {
  const lines = []
  if (impl.value.component) lines.push({ key: 'component', label: '组件', value: impl.value.component, code: true })
  if (impl.value.api) lines.push({ key: 'api', label: '接口', value: impl.value.api, code: true })
  if (impl.value.table) lines.push({ key: 'table', label: '数据表', value: impl.value.table, code: true })
  if (impl.value.decision) lines.push({ key: 'decision', label: '关键取舍', value: impl.value.decision, code: false })
  return lines
})

const empty = computed(() => rows.value.length === 0)
</script>

<template>
  <Teleport to="body">
    <Transition name="share-card" appear>
      <div class="revision-overlay" @mousedown.self="emit('close')">
        <section ref="panel" class="revision-panel impl-panel" role="dialog" aria-modal="true" aria-label="功能实现" tabindex="-1">
          <header class="revision-head">
            <div>
              <span class="eyebrow">怎么实现的</span>
              <h2>{{ feature.title }}</h2>
            </div>
            <button class="icon-btn" type="button" aria-label="关闭" @click="emit('close')">
              <Icon name="close" :size="18" />
            </button>
          </header>

          <p v-if="feature.summary" class="impl-summary">{{ feature.summary }}</p>

          <p v-if="empty" class="muted">这个功能的实现细节还没整理，先不多写。</p>
          <dl v-else class="impl-rows">
            <div v-for="row in rows" :key="row.key" class="impl-row">
              <dt>{{ row.label }}</dt>
              <dd :class="{ code: row.code }">{{ row.value }}</dd>
            </div>
          </dl>

          <p v-if="!empty && impl.decision" class="impl-note">
            取舍写的是这里的真实权衡，不是「性能好」这类空话。
          </p>

          <footer class="impl-foot">
            <a v-if="sourceURL" class="text-link" :href="sourceURL" target="_blank" rel="noopener noreferrer">
              在 GitHub 看源码 <Icon name="github" :size="14" />
            </a>
            <RouterLink v-if="feature.route" class="text-link" :to="feature.route">
              去用一用 <Icon name="arrowRight" :size="13" />
            </RouterLink>
          </footer>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>
