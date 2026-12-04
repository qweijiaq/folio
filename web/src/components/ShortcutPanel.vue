<script setup>
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { auth } from '../stores/auth'
import { ui } from '../stores/ui'
import { useModal } from '../composables/useModal'
import { hiddenEntries, shortcutList } from '../data/shortcuts'
import Icon from './Icon.vue'

// 快捷键面板：按 ? 打开，列出真实存在的快捷键与几个隐藏入口。
// Esc/焦点陷阱/滚动锁统一交给 useModal；输入框内不触发（由 App 的按键监听判断）。
const open = defineModel('open', { type: Boolean, default: false })
const router = useRouter()
const panel = ref(null)

useModal(open, { containerRef: panel, onClose: () => (open.value = false) })

const staff = computed(() => ['super_admin', 'admin'].includes(auth.user?.role))
const platform = typeof navigator !== 'undefined' ? navigator.platform || navigator.userAgent : ''
const shortcuts = computed(() => shortcutList(platform))
const hidden = computed(() => hiddenEntries({ staff: staff.value }))

function go(item) {
  open.value = false
  if (item.to === 'palette') {
    ui.searchOpen = true
    return
  }
  router.push(item.to)
}
</script>

<template>
  <Teleport to="body">
    <Transition name="palette">
      <div v-if="open" class="command-overlay" @mousedown.self="open = false">
        <section ref="panel" class="command-panel shortcuts-panel" role="dialog" aria-modal="true" aria-label="快捷键" tabindex="-1">
          <header class="command-input-row shortcuts-head">
            <Icon name="terminal" :size="18" />
            <strong>快捷键与隐藏入口</strong>
            <kbd>esc</kbd>
          </header>

          <div class="shortcuts-body">
            <h3>键盘</h3>
            <dl class="shortcuts-list">
              <div v-for="item in shortcuts" :key="item.label" class="shortcuts-row">
                <dt>{{ item.label }}</dt>
                <dd>
                  <kbd v-for="key in item.keys" :key="key">{{ key }}</kbd>
                </dd>
              </div>
            </dl>

            <h3>隐藏入口</h3>
            <ul class="shortcuts-entries">
              <li v-for="item in hidden" :key="item.label">
                <button type="button" class="shortcut-entry" @click="go(item)">
                  <span>{{ item.label }}</span>
                  <span class="shortcut-entry-hint">{{ item.hint }}</span>
                </button>
              </li>
            </ul>
            <p class="shortcuts-note">拼错或没生效的快捷键不会列在这里——只写真的能用的。</p>
          </div>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>
