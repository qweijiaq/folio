<script setup>
import { computed, ref } from 'vue'
import { findPath } from '../utils/tree'
import Icon from './Icon.vue'

// 文档树迷你地图：默认收起，展开后浮在正文右侧，显示当前文档在树里的路径
// 及最多 3 层缩进：当前节点高亮、兄弟节点淡化。不做全量渲染。
const props = defineProps({
  items: { type: Array, default: () => [] },
  activeId: { type: [Number, String], default: 0 }
})

const open = ref(false)
const path = computed(() => findPath(props.items, props.activeId))
const depth = computed(() => Math.max(0, path.value.length - 1))

// 路径 + 当前节点的直接兄弟（最多各取一层），避免大树上渲染过多。
const nodes = computed(() => {
  const chain = path.value
  if (!chain.length) return []
  const current = chain[chain.length - 1]
  const parentId = current.parentID
  const siblings = props.items.filter((item) => (item.parentID ?? null) === (parentId ?? null))
  const list = []
  chain.forEach((node, index) => {
    const indent = Math.min(index, 3)
    list.push({ id: node.id, title: node.title, indent, current: node.id === current.id, chain: true })
  })
  // 兄弟节点：在父级那一层显示，当前节点之外的兄弟淡化。
  for (const sib of siblings) {
    if (sib.id === current.id) continue
    list.push({ id: sib.id, title: sib.title, indent: Math.min(chain.length, 3), current: false, chain: false })
  }
  return list
})
</script>

<template>
  <div class="doc-minimap" :class="{ 'is-open': open }">
    <button
      type="button"
      class="doc-minimap-toggle"
      :aria-expanded="open"
      aria-controls="doc-minimap-panel"
      title="文档在地图里的位置"
      @click="open = !open"
    >
      <Icon name="layers" :size="15" />
      <span class="doc-minimap-toggle-text">位置</span>
    </button>

    <Transition name="perf-hud">
      <aside v-if="open" id="doc-minimap-panel" class="doc-minimap-panel" aria-label="文档树位置">
        <header class="doc-minimap-head">
          <span class="eyebrow">你在哪</span>
          <span class="doc-minimap-depth">第 {{ depth + 1 }} 层</span>
        </header>
        <ul class="doc-minimap-list">
          <li
            v-for="node in nodes"
            :key="node.id"
            :class="{ 'is-current': node.current, 'is-sibling': !node.chain }"
            :style="{ paddingLeft: `${node.indent * 12}px` }"
          >
            <RouterLink v-if="!node.current" :to="`/docs/${node.id}`" class="doc-minimap-link">{{ node.title }}</RouterLink>
            <span v-else class="doc-minimap-current">{{ node.title }}</span>
          </li>
        </ul>
        <p v-if="depth >= 3" class="doc-minimap-hint">…更深的层级已折叠</p>
      </aside>
    </Transition>
  </div>
</template>
