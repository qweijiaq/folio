#!/usr/bin/env node
// 体积预算门禁：读取 npm run build 产出的 web/dist/build-metrics.json，
// 首访、单 chunk 与总量任何一项越线都以非零码退出，适合放进 CI。
import { readFileSync, existsSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))
const metricsPath = resolve(here, '../web/dist/build-metrics.json')

const BUDGET = {
  firstVisitKB: 140,
  maxChunkGzipKB: 90,
  totalJsKB: 1300,
  diagramJsKB: 2800,
  diagramEntryGzipKB: 120,
  totalCssKB: 350
}

if (!existsSync(metricsPath)) {
  console.error('[bundle-budget] 未找到 web/dist/build-metrics.json，请先运行 npm run build')
  process.exit(1)
}

const metrics = JSON.parse(readFileSync(metricsPath, 'utf8'))
const failures = []
const check = (label, actual, limit) => {
  const ok = actual <= limit
  console.log(`[bundle-budget] ${ok ? 'ok  ' : 'FAIL'} ${label}: ${actual}KB / 预算 ${limit}KB`)
  if (!ok) failures.push(`${label} ${actual}KB 超过 ${limit}KB`)
}

check('首访', metrics.firstVisitKB ?? 0, BUDGET.firstVisitKB)
// 独立 Worker 的按图种分包不进入页面模块图，单独限制其全集和入口。
const chunks = metrics.routeChunks || []
const diagramKB = Math.round(chunks.filter(c => /^diagram-.*\.js$/.test(c.name))
  .reduce((sum, c) => sum + c.raw, 0) / 1024)
check('应用 JS', metrics.jsKB - diagramKB, BUDGET.totalJsKB)
check('图表 Worker 全部图种 JS', diagramKB, BUDGET.diagramJsKB)
check('CSS 总量', metrics.cssKB ?? 0, BUDGET.totalCssKB)

const chunkLimit = chunk => chunk.name.startsWith('diagram-diagramWorker-')
  ? BUDGET.diagramEntryGzipKB : BUDGET.maxChunkGzipKB
const oversized = chunks.filter(chunk => chunk.gzipKB > chunkLimit(chunk))
for (const chunk of oversized) {
  failures.push(`chunk ${chunk.name}（${chunk.route || '未知路由'}）${chunk.gzipKB}KB 超过 ${chunkLimit(chunk)}KB`)
  console.log(`[bundle-budget] FAIL chunk ${chunk.name}: ${chunk.gzipKB}KB / 预算 ${chunkLimit(chunk)}KB`)
}

if (failures.length) {
  console.error(`[bundle-budget] ${failures.length} 项超预算`)
  process.exit(1)
}
console.log('[bundle-budget] 全部通过')
