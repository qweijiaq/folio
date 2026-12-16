<script setup>
import { ref } from 'vue'
import { useModal } from '../composables/useModal'
import Icon from './Icon.vue'
import { scrollBehavior } from '../utils/motion'

defineProps({
  items: { type: Array, default: () => [] },
  activeId: { type: String, default: '' },
  title: { type: String, default: '目录' }
})

const open = ref(false)
const panel = ref(null)
// Esc/滚动锁/聚焦面板统一由 useModal 接管（容器 panel 带 tabindex="-1"）
useModal(open, { containerRef: panel, onClose: close })

// openDrawer 打开目录抽屉。
function openDrawer() {
  open.value = true
}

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
    target.scrollIntoView({ behavior: scrollBehavior(), block: 'start' })
    history.replaceState(null, '', `#${item.id}`)
  }
}
</script>

<template>
  <button class="toc-fab" type="button" aria-label="打开目录" :aria-expanded="open" @click="openDrawer">
    <Icon name="list" :size="17" />
    目录
  </button>

  <Teleport to="body">
    <Transition name="toc-drawer">
      <div v-if="open" class="toc-drawer-overlay" @mousedown.self="close">
        <aside ref="panel" class="toc-drawer" role="dialog" aria-modal="true" :aria-label="title" tabindex="-1">
          <header class="toc-drawer-head">
            <span>{{ title }}</span>
            <button class="icon-btn" type="button" aria-label="关闭目录" @click="close">
              <Icon name="close" :size="18" />
            </button>
          </header>
          <nav class="toc">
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
