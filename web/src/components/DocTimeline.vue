<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../api/client'
import { shortDate } from '../utils/format'

// 文章时间机器：滑动查看历次改版的元数据（标题/摘要是否变化），不展示正文 diff。
// 无版本时整块不渲染；staff 额外看到「查看完整版本差异」入口。
const props = defineProps({
  docId: { type: [Number, String], required: true },
  canEdit: { type: Boolean, default: false }
})

const items = ref([])
const loading = ref(true)
const expanded = ref(null)

onMounted(async () => {
  try {
    const data = await api.get(`/docs/${props.docId}/timeline`)
    items.value = data.items || []
  } catch {
    items.value = []
  } finally {
    loading.value = false
  }
})

// 只展示有实际变化的版本 + 最新一条，避免刷出一堆无差别记录。
const visible = computed(() => items.value)

function toggle(id) {
  expanded.value = expanded.value === id ? null : id
}
</script>

<template>
  <section v-if="!loading && visible.length" class="doc-timeline">
    <header class="about-section-head">
      <h2>版本时间轴</h2>
      <span class="about-section-note">{{ visible.length }} 个版本</span>
    </header>
    <ol class="doc-timeline-list">
      <li v-for="item in visible" :key="item.id" class="doc-timeline-item">
        <button
          type="button"
          class="doc-timeline-row"
          :aria-expanded="expanded === item.id"
          @click="toggle(item.id)"
        >
          <span class="doc-timeline-date">{{ shortDate(item.createdAt) }}</span>
          <span class="doc-timeline-tags">
            <span v-if="item.titleChanged" class="doc-timeline-tag">标题修改</span>
            <span v-if="item.abstractChanged" class="doc-timeline-tag">摘要修改</span>
            <span v-if="!item.titleChanged && !item.abstractChanged" class="doc-timeline-tag is-quiet">内容更新</span>
          </span>
          <span v-if="item.editorName" class="doc-timeline-editor">{{ item.editorName }}</span>
        </button>
        <div v-if="expanded === item.id" class="doc-timeline-detail">
          <p><span class="doc-timeline-label">标题</span>{{ item.title }}</p>
          <p v-if="item.abstract"><span class="doc-timeline-label">摘要</span>{{ item.abstract }}</p>
        </div>
      </li>
    </ol>
    <p v-if="canEdit" class="doc-timeline-staff">
      <RouterLink :to="`/write/${docId}`" class="text-link">查看完整版本差异（管理端）</RouterLink>
    </p>
  </section>
</template>
