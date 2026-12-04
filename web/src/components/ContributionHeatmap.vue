<script setup>
import { computed, onMounted, ref } from 'vue'
import { buildWeeks } from '../utils/heatmap'

// Git 贡献热力图：52 周 × 7 天方格，数据来自构建期脚本（运行时绝不跑 git）。
// 无数据时明确写「构建环境未提供 Git 历史」，不报错也不画空格子。
const payload = ref(null)
const failed = ref(false)

onMounted(async () => {
  try {
    const res = await fetch('/git-heatmap.json', { cache: 'no-store' })
    if (!res.ok) throw new Error('missing')
    payload.value = await res.json()
  } catch {
    failed.value = true
  }
})

const grid = computed(() => {
  const days = payload.value?.days || {}
  return buildWeeks(days, new Date())
})

const empty = computed(() => !payload.value || grid.value.total === 0)
const LEVEL_TITLES = ['无提交', '1–2 次', '3–5 次', '6+ 次']
</script>

<template>
  <div class="contribution-heatmap">
    <header class="about-section-head">
      <h2>提交节奏</h2>
      <span v-if="payload" class="about-section-note">近 52 周 · {{ grid.total }} 次提交</span>
    </header>

    <p v-if="failed" class="muted">构建环境未提供 Git 历史，这一块暂时空着。</p>
    <p v-else-if="empty" class="muted">最近 52 周还没有可展示的提交。</p>

    <template v-else>
      <div class="heatmap-scroll">
        <div class="heatmap-grid" role="img" :aria-label="`最近 52 周共 ${grid.total} 次提交的贡献方格`">
          <div v-for="(week, w) in grid.weeks" :key="w" class="heatmap-week">
            <span
              v-for="cell in week"
              :key="cell.date"
              class="heatmap-cell"
              :class="[`level-${cell.level}`, { future: cell.future }]"
              :title="cell.future ? `${cell.date} · 还没到` : `${cell.date} · ${cell.count} 次提交`"
            ></span>
          </div>
        </div>
      </div>
      <p class="heatmap-legend">
        <span>少</span>
        <span v-for="level in [0, 1, 2, 3]" :key="level" class="heatmap-cell" :class="`level-${level}`" :title="LEVEL_TITLES[level]"></span>
        <span>多</span>
      </p>
      <p class="heatmap-foot">按提交日期计数，覆盖从 {{ grid.from }} 到 {{ grid.to }}。</p>
    </template>
  </div>
</template>
