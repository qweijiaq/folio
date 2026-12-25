<script setup>
import { nextTick, ref, watch } from 'vue'
import { useModal } from '../composables/useModal'
import ChapterOutline from './ChapterOutline.vue'
import Icon from './Icon.vue'
import { scrollBehavior } from '../utils/motion'

const props = defineProps({
  hasSeries: Boolean,
  keepOnDesktop: Boolean,
  grouped: Boolean,
  items: { type: Array, default: () => [] },
  activeId: { type: String, default: '' },
  title: { type: String, default: '目录' }
})

const emit = defineEmits(['series'])
const open = ref(false)
const seriesView = ref(false)
const panel = ref(null)
// Esc/滚动锁/聚焦面板统一由 useModal 接管（容器 panel 带 tabindex="-1"）
useModal(open, { containerRef: panel, onClose: close })

function showContents(series) {
  seriesView.value = series
  if (series) emit('series')
  else nextTick(() => {
    const current = panel.value?.querySelector('[aria-current="location"]')
    if (current) current.scrollIntoView({ block: 'nearest', behavior: 'instant' })
  })
}

function openDrawer(series = false) {
  open.value = true
  showContents(series || (!props.items.length && props.hasSeries))
}

defineExpose({ openSeries: () => openDrawer(true), open, seriesView })
watch(() => props.hasSeries, visible => {
  if (!visible && seriesView.value) close()
})

// close 关闭目录抽屉。
function close() {
  if (!open.value) return
  open.value = false
}

// jump 滚动到选中的标题。
function jump(item) {
  close()
  const target = document.getElementById(item.id)
  if (target) {
    // 跨很多屏时跳过中间章节，避免沿途懒加载插图改变动画终点。
    const far = props.grouped && Math.abs(target.getBoundingClientRect().top) > 2 * window.innerHeight
    target.scrollIntoView({ behavior: far ? 'instant' : scrollBehavior(), block: 'start' })
    history.replaceState(history.state, '', `#${item.id}`)
  }
}
</script>

<template>
  <Teleport v-if="items.length || hasSeries" to="#article-toc-slot">
    <button class="icon-btn toc-trigger" :class="{ 'toc-trigger--wide': keepOnDesktop }" type="button"
      :aria-label="'打开' + title" aria-haspopup="dialog" :aria-expanded="open" @click="openDrawer()">
      <Icon name="list" :size="18" />
    </button>
  </Teleport>

  <Teleport to="body">
    <Transition name="toc-drawer">
      <div v-if="open" class="toc-drawer-overlay" @mousedown.self="close">
        <aside ref="panel" class="toc-drawer" role="dialog" aria-modal="true" :aria-label="title" tabindex="-1">
          <header class="toc-drawer-head">
            <div v-if="hasSeries && items.length" class="toc-views" role="group" aria-label="目录范围">
              <button type="button" :aria-pressed="!seriesView" @click="showContents(false)">本页目录</button>
              <button type="button" :aria-pressed="seriesView" @click="showContents(true)">合集篇目</button>
            </div>
            <span v-else>{{ hasSeries ? '合集篇目' : title }}</span>
            <button class="icon-btn" type="button" aria-label="关闭目录" @click="close">
              <Icon name="close" :size="18" />
            </button>
          </header>
          <slot v-if="seriesView" name="series" :close="close" />
          <ChapterOutline v-else-if="grouped" drawer :items="items" :active-id="activeId" @jump="jump" />
          <nav v-else class="toc">
            <a
              v-for="item in items"
              :key="item.id"
              :href="`#${item.id}`"
              :class="[`toc-level-${item.level}`, { active: activeId === item.id }]"
              :aria-current="activeId === item.id ? 'location' : undefined"
              @click.prevent="jump(item)"
            >
              {{ item.text }}
            </a>
          </nav>
        </aside>
      </div>
    </Transition>
  </Teleport>
</template>
