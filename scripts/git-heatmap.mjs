#!/usr/bin/env node
// 构建期生成 web/dist/git-heatmap.json：最近 52 周的提交计数。
// 运行时绝不执行 git（镜像里通常没有 .git，也没有 git 二进制）；
// 无 .git / git 不可用时输出空 days，组件据此显示降级文案，绝不阻断构建。
import { execFileSync } from 'node:child_process'
import { mkdirSync, writeFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))
const root = resolve(here, '..')
const outFile = resolve(root, 'web/dist/git-heatmap.json')

function gitLog() {
  try {
    return execFileSync('git', ['log', '--date=short', '--format=%ad', '--since=370 days ago'], {
      cwd: root,
      encoding: 'utf8',
      stdio: ['ignore', 'pipe', 'ignore'],
      timeout: 20000
    })
  } catch {
    return ''
  }
}

function main() {
  const today = new Date()
  const to = today.toISOString().slice(0, 10)
  const from = new Date(today.getFullYear() - 1, today.getMonth(), today.getDate()).toISOString().slice(0, 10)
  const days = {}
  for (const line of gitLog().split('\n')) {
    const match = line.match(/^(\d{4}-\d{2}-\d{2})/)
    if (!match) continue
    const date = match[1]
    if (date < from || date > to) continue
    days[date] = (days[date] || 0) + 1
  }
  const payload = { generatedAt: new Date().toISOString(), from, to, days }
  mkdirSync(dirname(outFile), { recursive: true })
  writeFileSync(outFile, JSON.stringify(payload))
  const total = Object.values(days).reduce((sum, n) => sum + n, 0)
  console.log(`[git-heatmap] ${Object.keys(days).length} 天 / ${total} 次提交 → web/dist/git-heatmap.json`)
}

main()
