<script setup>
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { auth } from '../stores/auth'
import { ui } from '../stores/ui'
import { useModal } from '../composables/useModal'
import { matchEgg } from '../data/easterEggs'
import { pickRandomDoc } from '../utils/randomDoc'
import { api } from '../api/client'
import { toast } from '../stores/toast'
import Icon from './Icon.vue'

const router = useRouter()
const input = ref(null)
const panel = ref(null)
const query = ref('')
const active = ref(0)

// Esc/滚动锁/回焦由 useModal 接管；聚焦保持原来的“搜索输入框”行为。
// searchOpen 的 Esc 关闭职责完全在本浮层（useModal 栈顶 → close()），
// App.vue 全局 Esc 不再碰 searchOpen。
useModal(() => ui.searchOpen, {
  containerRef: panel,
  onClose: close,
  focusOnOpen: () => input.value?.focus()
})

const staff = computed(() => ['super_admin', 'admin'].includes(auth.user?.role))

const quickLinks = computed(() => {
  const list = [
    { key: 'articles', label: '文章', hint: '浏览全部文章', icon: 'edit', to: { name: 'articles' }, keywords: 'post blog 写作 列表' },
    { key: 'docs', label: '知识库', hint: '手册、速查与清单', icon: 'book', to: { name: 'docs' }, keywords: 'docs 文档 知识库 手册' },
    { key: 'series', label: '合集', hint: '按系列阅读文章', icon: 'layers', to: { name: 'series' }, keywords: 'series 合集 系列' },
    { key: 'about', label: '关于', hint: '了解站点全部功能', icon: 'info', to: { name: 'about' }, keywords: 'about 关于 功能 帮助 介绍' },
    { key: 'graph', label: '知识图谱', hint: '双向链接关系图', icon: 'share', to: { name: 'graph' }, keywords: 'graph 图谱 关系 双链 网络' },
    { key: 'wander', label: '随机读一篇', hint: '让运气帮你挑', icon: 'spark', action: wander, keywords: 'random 随机 漫游 骰子' }
  ]
  if (auth.user) {
    list.push(
      { key: 'messages', label: '消息', hint: '私信与通知', icon: 'message', to: { name: 'messages' }, keywords: 'message 私信 通知' },
      { key: 'me', label: '我的空间', hint: '资料、收藏与历史', icon: 'user', to: { name: 'me' }, keywords: 'me 我的 收藏' }
    )
  }
  if (staff.value) {
    list.push(
      { key: 'write', label: '写文章', hint: '打开编辑器', icon: 'feather', to: { path: '/write' }, keywords: 'write 写作 新建' },
      { key: 'admin', label: '管理后台', hint: '内容、图片与站点设置', icon: 'settings', to: { name: 'admin' }, keywords: 'admin 后台 设置' }
    )
  }
  return list
})

const results = computed(() => {
  const q = query.value.trim().toLowerCase()
  const links = quickLinks.value.filter((item) => {
    if (!q) return true
    return `${item.label} ${item.hint} ${item.keywords}`.toLowerCase().includes(q)
  })
  const items = [...links]
  // 彩蛋优先展示在最前：命中特定词时给一条特殊结果，不挤掉普通搜索「搜索「x」」项。
  const egg = matchEgg(query.value, { staff: staff.value })
  if (egg) {
    items.unshift({
      key: `egg-${egg.word}`,
      label: `🥚 ${egg.label}`,
      hint: egg.hint,
      icon: 'spark',
      to: egg.to,
      toast: egg.toast
    })
  }
  if (q) {
    items.unshift({
      key: 'search',
      label: `搜索「${query.value.trim()}」`,
      hint: '在文章与文档中搜索',
      icon: 'search',
      to: { name: 'search', query: { q: query.value.trim() } }
    })
  }
  return items.slice(0, 7)
})

function close() {
  ui.searchOpen = false
}

function jump(item) {
  if (!item) return
  close()
  if (item.toast) toast(item.toast)
  if (item.action) {
    item.action()
    return
  }
  router.push(item.to)
}

// 随机漫游：在面板里拉一小批已发布文章再随机跳；接口自带可见性过滤，不会抽到私密内容。
async function wander() {
  try {
    const data = await api.get('/docs', { kind: 'article', pageSize: 100 })
    const doc = pickRandomDoc(data.items || [])
    if (!doc) {
      toast('没有可随机的内容', 'error')
      return
    }
    router.push(`/articles/${doc.id}`)
  } catch (err) {
    toast(err.message || '随机漫游失败', 'error')
  }
}

function onKeydown(event) {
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
    jump(results.value[active.value] || results.value[0])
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

watch(query, () => {
  active.value = 0
})
</script>

<template>
  <Teleport to="body">
    <Transition name="palette">
      <div v-if="ui.searchOpen" class="command-overlay" @mousedown.self="close">
        <div ref="panel" class="command-panel" role="dialog" aria-modal="true" aria-label="快速搜索与导航" tabindex="-1">
          <div class="command-input-row">
            <Icon name="search" :size="19" />
            <input
              ref="input"
              v-model="query"
              type="text"
              autocomplete="off"
              spellcheck="false"
              placeholder="搜索文章、文档，或跳转到…"
              aria-label="搜索或跳转"
              @keydown="onKeydown"
            />
            <kbd>esc</kbd>
          </div>

          <div class="command-list" role="listbox" aria-label="结果">
            <button
              v-for="(item, index) in results"
              :key="item.key"
              type="button"
              class="command-item"
              :class="{ active: index === active }"
              role="option"
              :aria-selected="index === active"
              @mouseenter="active = index"
              @click="jump(item)"
            >
              <span class="command-icon"><Icon :name="item.icon" :size="16" /></span>
              <span class="command-text">
                <strong>{{ item.label }}</strong>
                <small>{{ item.hint }}</small>
              </span>
              <kbd v-if="index === active">↵</kbd>
            </button>
            <p v-if="!results.length" class="command-empty">
              没有匹配的入口。按 Enter 直接搜索「{{ query.trim() }}」。
            </p>
          </div>

          <footer class="command-foot">
            <span><kbd>↑</kbd><kbd>↓</kbd> 选择</span>
            <span><kbd>↵</kbd> 打开</span>
            <span><kbd>esc</kbd> 关闭</span>
            <span class="command-brand">知微 · 快速导航</span>
          </footer>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>
