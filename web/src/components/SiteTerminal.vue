<script setup>
import { nextTick, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api/client'
import { auth } from '../stores/auth'
import { setTheme } from '../stores/ui'
import { useModal } from '../composables/useModal'
import { COMMAND_HELP, THEMES, parseCommand } from '../utils/terminalCommands'

// 站点终端：Ctrl+` 或命令面板打开。命令解析走白名单分派，绝不 eval。
// 历史记录存 localStorage，上下方向键回溯。
const props = defineProps({ open: { type: Boolean, default: false } })
const emit = defineEmits(['close'])

const HISTORY_KEY = 'folio-terminal-history'
const router = useRouter()
const panel = ref(null)
const input = ref(null)
const line = ref('')
const history = ref(loadHistory())
const historyIndex = ref(-1)
const output = ref([
  { type: 'info', text: '知微终端 · 输入 help 查看命令' }
])

function loadHistory() {
  try {
    const raw = window.localStorage.getItem(HISTORY_KEY)
    return raw ? JSON.parse(raw) : []
  } catch {
    return []
  }
}

function saveHistory() {
  try {
    window.localStorage.setItem(HISTORY_KEY, JSON.stringify(history.value.slice(-50)))
  } catch {
    /* 忽略配额错误 */
  }
}

useModal(() => props.open, {
  containerRef: panel,
  onClose: () => emit('close'),
  focusOnOpen: () => input.value?.focus()
})

function print(text, type = 'out') {
  output.value.push({ type, text })
}

function scrollToBottom() {
  nextTick(() => {
    if (panel.value) panel.value.scrollTop = panel.value.scrollHeight
  })
}

const typeLabels = {
  article: '文章',
  doc: '文档',
  faq: '问答',
  reading: '书单',
  report: '报告'
}
const typeRoutes = {
  article: 'articles',
  doc: 'docs',
  faq: 'faq',
  reading: 'reading',
  report: 'reports'
}

async function run(cmd) {
  if (!cmd.name) return
  switch (cmd.name) {
    case 'help':
      for (const [name, desc] of COMMAND_HELP) print(`${name.padEnd(28)} ${desc}`, 'dim')
      break
    case 'ls':
      for (const [kind, label] of Object.entries(typeLabels)) print(`${kind.padEnd(10)} ${label}`)
      break
    case 'clear':
      output.value = []
      break
    case 'whoami':
      print(auth.user ? `${auth.user.nickname} (@${auth.user.username}) · ${auth.user.role}` : '未登录（访客）')
      break
    case 'theme': {
      const target = cmd.args[0]
      if (!THEMES.includes(target)) {
        print(`主题需为：${THEMES.join(' / ')}`, 'err')
        break
      }
      setTheme(target)
      print(`已切换到 ${target} 主题`)
      break
    }
    case 'open':
    case 'cat': {
      const target = cmd.args.join(' ').trim()
      if (!target) {
        print(`${cmd.name} 需要 id 或标题`, 'err')
        break
      }
      await openContent(target)
      break
    }
    case 'find': {
      const keyword = cmd.args.join(' ').trim()
      if (!keyword) {
        print('find 需要关键词', 'err')
        break
      }
      await findContent(keyword)
      break
    }
    default:
      print(`未知命令：${cmd.name}。输入 help 查看可用命令。`, 'err')
  }
}

async function openContent(target) {
  // 数字按 id 跳转；否则按标题搜索取第一条。
  if (/^\d+$/.test(target)) {
    try {
      const data = await api.get(`/docs/${target}`)
      const doc = data.doc || data
      const section = doc.kind === 'doc' ? 'docs' : doc.kind === 'article' ? 'articles' : (typeRoutes[doc.kind] || 'articles')
      emit('close')
      router.push(doc.kind === 'faq' ? '/faq' : doc.kind === 'reading' ? '/reading' : doc.kind === 'report' ? '/reports' : `/${section}/${doc.id}`)
      return
    } catch {
      print(`找不到 id=${target}`, 'err')
      return
    }
  }
  const hit = await findContent(target, true)
  if (hit) {
    emit('close')
    router.push(hit.url)
  }
}

async function findContent(keyword, silent = false) {
  try {
    const data = await api.get('/search', { q: keyword, pageSize: 5 })
    const items = data.items || []
    if (!items.length) {
      if (!silent) print(`没有找到「${keyword}」`, 'dim')
      return null
    }
    for (const doc of items) {
      const section = doc.kind === 'doc' ? 'docs' : 'articles'
      if (!silent) print(`${String(doc.id).padEnd(6)} [${typeLabels[doc.kind] || doc.kind}] ${doc.title}`, 'dim')
    }
    const first = items[0]
    return { url: `/${first.kind === 'doc' ? 'docs' : 'articles'}/${first.id}` }
  } catch (err) {
    if (!silent) print(`搜索失败：${err?.message || '未知错误'}`, 'err')
    return null
  }
}

async function submit() {
  const raw = line.value.trim()
  if (!raw) return
  output.value.push({ type: 'cmd', text: raw })
  history.value.push(raw)
  history.value = history.value.slice(-50)
  saveHistory()
  historyIndex.value = -1
  line.value = ''
  await run(parseCommand(raw))
  scrollToBottom()
}

function onKeydown(event) {
  if (event.key === 'ArrowUp') {
    event.preventDefault()
    if (!history.value.length) return
    historyIndex.value = historyIndex.value < 0 ? history.value.length - 1 : Math.max(0, historyIndex.value - 1)
    line.value = history.value[historyIndex.value]
  } else if (event.key === 'ArrowDown') {
    event.preventDefault()
    if (historyIndex.value < 0) return
    historyIndex.value += 1
    if (historyIndex.value >= history.value.length) {
      historyIndex.value = -1
      line.value = ''
    } else {
      line.value = history.value[historyIndex.value]
    }
  }
}

watch(() => props.open, (open) => {
  if (open) scrollToBottom()
})
</script>

<template>
  <Transition name="lightbox-fade">
    <div v-if="open" class="site-terminal" role="dialog" aria-modal="true" aria-label="站点终端" @click.self="emit('close')">
      <div ref="panel" class="site-terminal-panel">
        <header class="site-terminal-head">
          <span>知微:~$</span>
          <button type="button" aria-label="关闭" @click="emit('close')">✕</button>
        </header>
        <div class="site-terminal-output">
          <p v-for="(row, i) in output" :key="i" :class="`term-${row.type}`">
            <span v-if="row.type === 'cmd'" class="term-prompt">$ </span>{{ row.text }}
          </p>
        </div>
        <div class="site-terminal-input">
          <span class="term-prompt">$</span>
          <input
            ref="input"
            v-model="line"
            type="text"
            autocomplete="off"
            autocapitalize="off"
            spellcheck="false"
            aria-label="终端输入"
            @keydown.enter="submit"
            @keydown="onKeydown"
          />
        </div>
      </div>
    </div>
  </Transition>
</template>
