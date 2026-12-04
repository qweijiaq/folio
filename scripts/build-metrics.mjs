#!/usr/bin/env node
// 构建后生成 web/dist/build-metrics.json：各 chunk 的 raw/gzip 体积与归属路由。
// 归属/闭包/体积换算的纯逻辑在 web/src/utils/buildMetrics.js（有单测），
// 这里只做文件 IO 与 gzip。不引入任何依赖：Node 自带 zlib。
import { readFileSync, readdirSync, statSync, writeFileSync, existsSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { gzipSync } from 'node:zlib'
import { formatChunk, firstVisitBytes, parseIndexAssets } from '../web/src/utils/buildMetrics.js'

const here = dirname(fileURLToPath(import.meta.url))
const root = resolve(here, '..')
const dist = resolve(root, 'web/dist')
const assetsDir = join(dist, 'assets')

function gzipBytes(buffer) {
  return gzipSync(buffer, { level: 9 }).length
}

function collect(dir) {
  return readdirSync(dir)
    .filter((name) => /\.(js|css)$/.test(name))
    .map((name) => {
      const path = join(dir, name)
      const buffer = readFileSync(path)
      const size = statSync(path).size
      return {
        name,
        raw: size,
        gzip: gzipBytes(buffer)
      }
    })
}

function main() {
  if (!existsSync(assetsDir)) {
    console.warn('[build-metrics] 未找到 web/dist/assets，跳过（先 npm run build）')
    return
  }
  const chunks = collect(assetsDir)
  const indexPath = join(dist, 'index.html')
  const indexHTML = existsSync(indexPath) ? readFileSync(indexPath, 'utf8') : ''
  const htmlGzip = indexPath && existsSync(indexPath) ? gzipBytes(readFileSync(indexPath)) : 0
  const firstVisitChunks = parseIndexAssets(indexHTML)
  const firstVisit = firstVisitBytes(htmlGzip, firstVisitChunks, chunks)
  const js = chunks.filter((chunk) => chunk.name.endsWith('.js'))
  const css = chunks.filter((chunk) => chunk.name.endsWith('.css'))

  const payload = {
    generatedAt: new Date().toISOString(),
    firstVisitKB: Math.round(firstVisit / 1024),
    htmlKB: Math.round(htmlGzip / 1024),
    jsKB: Math.round(js.reduce((sum, chunk) => sum + chunk.raw, 0) / 1024),
    cssKB: Math.round(css.reduce((sum, chunk) => sum + chunk.raw, 0) / 1024),
    firstVisitChunks,
    routeChunks: chunks.map(formatChunk).sort((a, b) => b.gzip - a.gzip)
  }
  writeFileSync(join(dist, 'build-metrics.json'), JSON.stringify(payload, null, 2))
  console.log(
    `[build-metrics] ${chunks.length} 个 chunk，首访约 ${payload.firstVisitKB}KB（${firstVisitChunks.length} 个文件）→ web/dist/build-metrics.json`
  )
}

main()
