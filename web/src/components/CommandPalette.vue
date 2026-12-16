<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ui } from '../stores/ui'
import { useGuardedAsync } from '../composables/useRequest'
import { kindDetailPath, kindLabel } from '../utils/kinds'
import { useModal } from '../composables/useModal'
import { searchContent } from '../api/search'
import HighlightText from './HighlightText.vue'
import Icon from './Icon.vue'

const router = useRouter()
const input = ref(null)
const panel = ref(null)
const list = ref(null)
const query = ref('')
const active = ref(0)

// Esc/滚动锁/回焦由 useModal 接管；聚焦保持原来的“搜索输入框”行为。
// searchOpen 的 Esc 关闭职责完全在本浮层（useModal 栈顶 → close()），
// App.vue 全局 Esc 不再碰 searchOpen。
useModal(() => ui.searchOpen, {
  containerRef: panel,
  onClose: close,
  focusOnOpen: () => input.value?.focus({ preventScroll: true })
})

// 内容搜索结果：有输入时防抖 250ms 拉一次 /api/search，最多 5 条。
const remoteDocs = ref([])
const remoteLoading = ref(false)
const remoteError = ref(false)
const remote = useGuardedAsync()
watch(query, (text, _, onCleanup) => {
  active.value = 0
  if (list.value) list.value.scrollTop = 0
  remoteDocs.value = []
  remoteError.value = false
  const q = text.trim()
  remoteLoading.value = Boolean(q)
  if (!q) return
  const timer = setTimeout(async () => {
    const { stale, value, error } = await remote.run(({ signal }) => searchContent({ q }, signal))
    if (stale) return
    remoteLoading.value = false
    remoteError.value = Boolean(error)
    if (!error) remoteDocs.value = (value.items || []).slice(0, 5)
  }, 250)
  onCleanup(() => {
    clearTimeout(timer)
    remote.abort()
  })
})

// 全站搜索始终排在首位，方向键可直接选中内容。
const results = computed(() => {
  const q = query.value.trim()
  if (!q) return []
  return [
    {
      key: 'search',
      label: `搜索「${q}」`,
      hint: remoteError.value ? '内容搜索暂不可用' : '搜索全站',
      icon: 'search',
      to: { name: 'search', query: { q } }
    },
    ...remoteDocs.value.map(doc => ({
      key: `doc-${doc.id}`,
      label: doc.title,
      hint: kindLabel(doc.kind),
      icon: doc.kind === 'doc' ? 'book' : 'edit',
      to: kindDetailPath(doc.kind, doc.id)
    }))
  ]
})

// close 关闭命令面板并恢复焦点。
function close() {
  ui.searchOpen = false
}

// jump 执行选中的命令项跳转。
function jump(item) {
  if (!item) return
  close()
  router.push(item.to)
}

// onKeydown 处理命令面板的方向键、回车与 Esc。
function onKeydown(event) {
  if (event.isComposing) return
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    if (!results.value.length) return
    active.value = (active.value + 1) % results.value.length
  } else if (event.key === 'ArrowUp') {
    event.preventDefault()
    if (!results.value.length) return
    active.value = (active.value - 1 + results.value.length) % results.value.length
  } else if (event.key === 'Enter') {
    event.preventDefault()
    // 有输入且停在默认项（那条「搜索「x」」）时，回车直落完整搜索页；
    // 已经用方向键选到具体条目，回车就打开那一条，键盘不必绕回鼠标。
    jump(results.value[active.value] || results.value[0])
  }
  if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
    nextTick(() => list.value?.querySelector('.active')?.scrollIntoView({ block: 'nearest' }))
  }
  // Escape 不在这里处理：useModal 栈顶统一关，Tab 陷阱同层复用全局按键监听
}


watch(
  () => ui.searchOpen,
  (open) => {
    if (open) {
      active.value = 0
    } else {
      query.value = ''
    }
  }
)
</script>

<template>
  <Teleport to="body">
    <Transition name="palette">
      <div v-if="ui.searchOpen" class="command-overlay" @mousedown.self="close">
        <div ref="panel" class="command-panel quick-search" role="dialog" aria-modal="true" aria-label="快速搜索" tabindex="-1">
          <div class="command-input-row">
            <Icon name="search" :size="19" />
            <input
              ref="input"
              v-model="query"
              type="text"
              autocomplete="off"
              spellcheck="false"
              placeholder="搜索文章、文档和项目…"
              aria-label="搜索内容"
              @keydown="onKeydown"
            />
            <kbd>esc</kbd>
          </div>

          <div ref="list" class="command-list" :aria-busy="remoteLoading" role="listbox" aria-label="结果">
            <div class="command-group">
              <button
                v-for="(item, index) in results"
                :key="item.key"
                type="button"
                class="command-item"
                :class="{ active: index === active }"
                role="option"
                :aria-selected="index === active"
                @mousemove="active = index"
                @click="jump(item)"
              >
                <span class="command-icon"><Icon :name="item.icon" :size="16" /></span>
                <span class="command-text">
                  <strong><HighlightText :text="item.label" :query="item.key.startsWith('doc-') ? query : ''" /></strong>
                  <small>{{ item.hint }}</small>
                </span>
                <kbd aria-hidden="true">↵</kbd>
              </button>
            </div>
            <p v-if="remoteLoading" role="status" class="command-empty">正在查找相关内容…</p>
            <p v-else-if="!query.trim()" class="command-empty">输入关键词查找内容</p>
          </div>
          <footer class="command-foot">
            <span><kbd>↑</kbd><kbd>↓</kbd> 选择</span>
            <span><kbd>↵</kbd> 打开</span>
            <span><kbd>esc</kbd> 关闭</span>
          </footer>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>
