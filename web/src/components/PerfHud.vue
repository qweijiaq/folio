<script setup>
import { computed, onMounted, ref } from 'vue'
import { useWebVitals } from '../composables/useWebVitals'
import { useModal } from '../composables/useModal'
import Icon from './Icon.vue'
import RequestWaterfall from './RequestWaterfall.vue'

// 性能 HUD：面试官问「做过什么优化」时打开，看的是这次浏览器会话的真实数字。
// 数据来源分两侧——LCP/CLS/请求数是浏览器实测，首屏 JS 是构建实测（build-metrics.json）。
// 隐私模式或 observer 不可用时显示「—」，绝不写 0。
const open = ref(false)
const tab = ref('vitals')
const panel = ref(null)
const build = ref(null)
const { lcp, cls, resources, requestCount, navigation, supported } = useWebVitals()

useModal(open, { containerRef: panel, onClose: () => (open.value = false) })

onMounted(async () => {
  try {
    // 构建产物：dev 模式没有这个文件，失败时保持 null，UI 显示「构建后可用」。
    const res = await fetch('/build-metrics.json', { cache: 'no-store' })
    if (res.ok) build.value = await res.json()
  } catch {
    build.value = null
  }
})

function ms(value) {
  if (value === null || value === undefined) return '—'
  return `${Math.round(value)}ms`
}

function fixed(value, digits = 3) {
  if (value === null || value === undefined) return '—'
  return Number(value).toFixed(digits)
}

const items = computed(() => [
  { key: 'lcp', label: 'LCP', value: ms(lcp.value), source: '浏览器实测', note: '最大内容绘制' },
  { key: 'cls', label: 'CLS', value: fixed(cls.value), source: '浏览器实测', note: '累计布局偏移' },
  {
    key: 'js',
    label: '首屏 JS',
    value: build.value ? `${build.value.firstVisitKB}KB` : '—',
    source: build.value ? `构建实测 ${build.value.generatedAt?.slice(0, 7) || ''}` : '构建后可用',
    note: 'HTML + 入口 JS/CSS，gzip'
  },
  {
    key: 'requests',
    label: '请求数',
    value: requestCount.value === null ? '—' : String(requestCount.value),
    source: '浏览器实测',
    note: '本次加载的资源条目'
  }
])

const tabs = [
  { key: 'vitals', label: '指标' },
  { key: 'waterfall', label: '请求' }
]

function toggle() {
  open.value = !open.value
}
</script>

<template>
  <div class="perf-hud">
    <button
      type="button"
      class="perf-hud-trigger"
      :aria-expanded="open"
      aria-controls="perf-hud-panel"
      title="性能面板（本次会话实测）"
      @click="toggle"
    >
      <Icon name="chart" :size="16" />
      <span class="perf-hud-trigger-text">性能</span>
    </button>

    <Teleport to="body">
      <Transition name="perf-hud">
        <div v-if="open" class="perf-hud-overlay" @mousedown.self="open = false">
          <section
            id="perf-hud-panel"
            ref="panel"
            class="perf-hud-panel"
            role="dialog"
            aria-modal="false"
            aria-label="性能面板"
            tabindex="-1"
          >
            <header class="perf-hud-head">
              <div>
                <p class="eyebrow">这个页面</p>
                <h2>性能实测</h2>
              </div>
              <button type="button" class="perf-hud-close" aria-label="关闭性能面板" @click="open = false">
                <Icon name="close" :size="16" />
              </button>
            </header>

            <div class="perf-hud-tabs" role="tablist" aria-label="性能面板视图">
              <button
                v-for="item in tabs"
                :key="item.key"
                type="button"
                role="tab"
                class="perf-hud-tab"
                :class="{ 'is-active': tab === item.key }"
                :aria-selected="tab === item.key"
                @click="tab = item.key"
              >
                {{ item.label }}
              </button>
            </div>

            <template v-if="tab === 'vitals'">
              <dl class="perf-hud-grid">
                <div v-for="item in items" :key="item.key" class="perf-hud-item">
                  <dt>{{ item.label }}</dt>
                  <dd>{{ item.value }}</dd>
                  <p class="perf-hud-note">{{ item.note }}</p>
                  <p class="perf-hud-source">{{ item.source }}</p>
                </div>
              </dl>
              <p v-if="!supported" class="perf-hud-hint">当前浏览器未开放 PerformanceObserver，指标显示「—」。</p>
              <p v-else-if="navigation" class="perf-hud-hint">
                TTFB {{ Math.round(navigation.ttfb) }}ms · DOMContentLoaded {{ Math.round(navigation.domContentLoaded) }}ms ·
                加载完成 {{ Math.round(navigation.load) }}ms
              </p>
              <p class="perf-hud-foot">
                数字来自你的浏览器与本次构建，不是演示数据。首屏 JS 取自构建时对入口资源的 gzip 实测。
              </p>
            </template>

            <RequestWaterfall v-else :items="resources" />
          </section>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>
