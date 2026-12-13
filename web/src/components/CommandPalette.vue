<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { auth } from '../stores/auth'
import { ui } from '../stores/ui'
import { useGuardedAsync } from '../composables/useRequest'
import { kindDetailPath, kindLabel } from '../utils/kinds'
import { useModal } from '../composables/useModal'
import { matchEgg } from '../data/easterEggs'
import { pickRandomDoc } from '../utils/randomDoc'
import { api } from '../api/client'
import { toast } from '../stores/toast'
import { getRecentVisits, recordVisit } from '../composables/useRecentVisits'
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

const staff = computed(() => ['super_admin', 'admin'].includes(auth.user?.role))

const quickLinks = computed(() => {
  const list = [
    { key: 'articles', label: '文章', hint: '浏览全部文章', icon: 'edit', to: { name: 'articles' }, keywords: 'post blog 写作 列表' },
    { key: 'docs', label: '知识库', hint: '手册、速查与清单', icon: 'book', to: { name: 'docs' }, keywords: 'docs 文档 知识库 手册' },
    { key: 'series', label: '合集', hint: '按系列阅读文章', icon: 'layers', to: { name: 'series' }, keywords: 'series 合集 系列' },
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

// 内容搜索结果：有输入时防抖 250ms 拉一次 /api/search，最多 5 条。
const recentRef = ref([])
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
    const { stale, value, error } = await remote.run(({ signal }) => api.get('/search', { q }, { signal }))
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

// 分组结果：跳转 / 最近 / 内容 / 彩蛋。键盘用扁平索引跨组连续。
const groups = computed(() => {
  const q = query.value.trim().toLowerCase()
  const links = quickLinks.value.filter((item) => {
    if (!q) return true
    return `${item.label} ${item.hint} ${item.keywords}`.toLowerCase().includes(q)
  })
  const out = []
  out.push({ key: 'jump', label: '跳转', items: links })

  if (!q) {
    const recent = recentRef.value.map((v) => ({
      key: `recent-${v.path}`,
      label: v.title,
      hint: '最近打开',
      icon: v.kind === 'doc' ? 'book' : 'edit',
      to: v.path
    }))
    if (recent.length) out.push({ key: 'recent', label: '最近', items: recent })
  }

  if (q && remoteDocs.value.length) {
    out.push({
      key: 'content',
      label: '内容',
      items: remoteDocs.value.map((doc) => ({
        key: `doc-${doc.id}`,
        label: doc.title,
        hint: kindLabel(doc.kind),
        icon: doc.kind === 'doc' ? 'book' : 'edit',
        to: doc.kind === 'faq' ? fullSearchTo.value : kindDetailPath(doc.kind, doc.id)
      }))
    })
  }

  const egg = matchEgg(query.value, { staff: staff.value })
  if (egg) {
    out.push({
      key: 'egg',
      label: '彩蛋',
      items: [{ key: `egg-${egg.word}`, label: `🥚 ${egg.label}`, hint: egg.hint, icon: 'spark', to: egg.to, toast: egg.toast }]
    })
  }

  return out.filter((group) => group.items.length)
})

// 扁平化后的结果顺序，供键盘上下与回车使用。
const results = computed(() => {
  const flat = groups.value.flatMap((group) => group.items)
  if (query.value.trim()) {
    // 始终给一条「搜索「x」」兜底项（放最前），保证有真实搜索入口。
    flat.unshift({
      key: 'search',
      label: `搜索「${query.value.trim()}」`,
      hint: remoteError.value ? '内容搜索暂不可用' : '在文章与文档中搜索',
      icon: 'search',
      to: { name: 'search', query: { q: query.value.trim() } }
    })
  }
  return flat
})

// 分组渲染用：把扁平项按 groups 顺序切片，再在渲染时补一个「搜索」项在最顶。
const renderGroups = computed(() => {
  const g = groups.value.map((group) => ({ ...group }))
  if (query.value.trim()) {
    g.unshift({ key: 'search-group', label: '', items: [results.value[0]] })
  }
  return g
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
  // 记录最近访问（仅内容详情页，recordVisit 内部已过滤）。
  if (typeof item.to === 'string') {
    recordVisit({ path: item.to, title: item.label, kind: item.to.startsWith('/docs') ? 'doc' : 'article' })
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

// 完整搜索页：浮层只列 5 条做快速跳转，语义与 /search 页不同，底部那行提示
// 与这里共用同一个落点，输入为空时不显示（此时回车只会打开高亮的快捷入口）。
const fullSearchTo = computed(() => ({ name: 'search', query: { q: query.value.trim() } }))

watch(
  () => ui.searchOpen,
  (open) => {
    if (open) {
      active.value = 0
      recentRef.value = getRecentVisits()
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
        <div ref="panel" class="command-panel quick-search" role="dialog" aria-modal="true" aria-label="快速搜索与导航" tabindex="-1">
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

          <div ref="list" class="command-list" :aria-busy="remoteLoading" role="listbox" aria-label="结果">
            <div v-for="group in renderGroups" :key="group.key" class="command-group">
              <p v-if="group.label" class="command-group-label">{{ group.label }}</p>
              <button
                v-for="item in group.items"
                :key="item.key"
                type="button"
                class="command-item"
                :class="{ active: results.indexOf(item) === active }"
                role="option"
                :aria-selected="results.indexOf(item) === active"
                @mousemove="active = results.indexOf(item)"
                @click="jump(item)"
              >
                <span class="command-icon"><Icon :name="item.icon" :size="16" /></span>
                <span class="command-text">
                  <strong>{{ item.label }}</strong>
                  <small>{{ item.hint }}</small>
                </span>
                <kbd aria-hidden="true">↵</kbd>
              </button>
            </div>
            <p v-if="remoteLoading" role="status" class="command-empty">正在查找相关内容…</p>
            <p v-else-if="query.trim() && !remoteError && results.length === 1" class="command-empty">没有匹配的快捷入口，按回车搜索全站。</p>
            <p v-else-if="!results.length" class="command-empty">
              没有匹配的入口。按 Enter 直接搜索「{{ query.trim() }}」。
            </p>
          </div>

          <!-- 浮层是「快速跳转」（最多 5 条），完整结果在 /search 页：这里给一行显式出口，
               免得读者以为搜不到就是没有。默认停在首项（即完整搜索）时按回车直达此页。 -->
          <RouterLink v-if="query.trim()" class="command-tip" :to="fullSearchTo" @click="close">
            <span class="command-term">进入完整搜索「{{ query.trim() }}」</span><span aria-hidden="true">→</span>
          </RouterLink>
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
