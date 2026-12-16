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
check('JS 总量', metrics.jsKB ?? 0, BUDGET.totalJsKB)
check('CSS 总量', metrics.cssKB ?? 0, BUDGET.totalCssKB)

const oversized = (metrics.routeChunks || []).filter((chunk) => (chunk.gzipKB ?? 0) > BUDGET.maxChunkGzipKB)
for (const chunk of oversized) {
  failures.push(`chunk ${chunk.name}（${chunk.route || '未知路由'}）${chunk.gzipKB}KB 超过 ${BUDGET.maxChunkGzipKB}KB`)
  console.log(`[bundle-budget] FAIL chunk ${chunk.name}: ${chunk.gzipKB}KB / 预算 ${BUDGET.maxChunkGzipKB}KB`)
}

if (failures.length) {
  console.error(`[bundle-budget] ${failures.length} 项超预算`)
  process.exit(1)
}
console.log('[bundle-budget] 全部通过')
