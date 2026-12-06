<script setup>
import { computed, onMounted, ref } from 'vue'
import { useWebVitals } from '../composables/useWebVitals'
import { useModal } from '../composables/useModal'
import Icon from './Icon.vue'
import RequestWaterfall from './RequestWaterfall.vue'

// 性能 HUD：面试官问「做过什么优化」时打开，看的是这次浏览器会话的真实数字。
// 数据来源分两侧——LCP/CLS/请求数是浏览器实测，首屏 JS 是构建实测（build-metrics.json）。
// 口径三层，别混着读：LCP/CLS 是「本次加载」的（load 级指标，跨路由无法重置）；
// 请求数拆成「本次路由」与「会话累计」两行；首屏 JS 是构建期的，与路由无关。
// 隐私模式或 observer 不可用时显示「—」，绝不写 0。
const open = ref(false)
const tab = ref('vitals')
const panel = ref(null)
const build = ref(null)
const {
  lcp,
  cls,
  routeResources,
  routeRequestCount,
  sessionRequestCount,
  routeChangedAt,
  navigation,
  supported
} = useWebVitals()

// 水位线还是 0 = 还没切过页，这时「本次路由」其实就是「本次加载」：文案按实际口径写，
// 别让人以为首屏做过一次路由切换。
const baseline = computed(() => !routeChangedAt.value)
const routeLabel = computed(() => (baseline.value ? '本次加载' : '本次路由'))
// 水位线校验用：本次路由里最早那条的 startTime（没有条目时 -1）。
// 挂到面板的 data 属性上，e2e 直接读数字断言「每条都在水位线之后」，不用猜文案。
const minRouteStart = computed(() =>
  routeResources.value.length ? Math.min(...routeResources.value.map((item) => item.startTime)) : -1
)

// 性能面板是常驻小工具而非模态：不锁页面滚动，只保留 Esc 关闭与焦点归还。
useModal(open, { containerRef: panel, lockScroll: false, onClose: () => (open.value = false) })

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

function count(value) {
  return value === null || value === undefined ? '—' : String(value)
}

const items = computed(() => [
  { key: 'lcp', label: 'LCP（本次加载）', value: ms(lcp.value), source: '浏览器实测', note: '最大内容绘制' },
  { key: 'cls', label: 'CLS（本次加载）', value: fixed(cls.value), source: '浏览器实测', note: '累计布局偏移' },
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
    // 两行：本次路由（切页后新增的条目）/ 会话累计（本次加载至今全部条目）。
    // 还没切过页时第一行按「本次加载」写，与它的实际口径一致。
    lines: [
      { key: 'route', label: routeLabel.value, value: count(routeRequestCount.value) },
      { key: 'session', label: '会话累计', value: count(sessionRequestCount.value) }
    ],
    source: '浏览器实测',
    note: baseline.value ? '还没切页，本次加载 = 本次浏览至今' : '本次路由 = 切页后新落地的资源条目'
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
            :data-route-baseline="baseline ? '1' : '0'"
            :data-route-min-start="minRouteStart"
            :data-route-watermark="Math.round(routeChangedAt)"
            :data-route-count="routeRequestCount ?? -1"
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
                <div v-for="item in items" :key="item.key" class="perf-hud-item" :data-metric="item.key">
                  <dt>{{ item.label }}</dt>
                  <template v-if="item.lines">
                    <dd
                      v-for="line in item.lines"
                      :key="line.key"
                      class="perf-hud-value perf-hud-line"
                      :data-line="line.key"
                    >
                      <span class="perf-hud-line-label">{{ line.label }}</span>
                      <span class="perf-hud-line-num">{{ line.value }}</span>
                    </dd>
                  </template>
                  <dd v-else class="perf-hud-value">{{ item.value }}</dd>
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
                数字来自你的浏览器与本次构建，不是演示数据。LCP/CLS 是本次页面加载的指标，切页不会重置；
                请求数按切页时刻分「本次路由」与「会话累计」两行，还没切页时第一行就是「本次加载」。
                首屏 JS 取自构建时对入口资源的 gzip 实测。
              </p>
            </template>

            <RequestWaterfall v-else :items="routeResources" :scope-label="routeLabel" />
          </section>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>
