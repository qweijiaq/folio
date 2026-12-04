#!/usr/bin/env node
// 构建期生成 web/dist/code-history.json：三个代表文件的最近 12 条提交。
// 与 git-heatmap 同一约束：运行时绝不执行 git；无 .git 时输出空数组并正常退出。
import { execFileSync } from 'node:child_process'
import { mkdirSync, writeFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))
const root = resolve(here, '..')
const outFile = resolve(root, 'web/dist/code-history.json')

// 固定三个「讲得清演进」的文件：双链、手绘引擎、SSR 首屏。
const FILES = ['server/handlers/wiki.go', 'web/src/utils/sketch.js', 'server/handlers/home_shell.go']
const LIMIT = 12

function logFor(file) {
  try {
    const text = execFileSync('git', ['log', '--follow', '--date=short', '--format=%H|%ad|%s', `-${LIMIT}`, '--', file], {
      cwd: root,
      encoding: 'utf8',
      stdio: ['ignore', 'pipe', 'ignore'],
      timeout: 20000
    })
    return text
      .split('\n')
      .filter(Boolean)
      .map((line) => {
        const [hash, date, ...subject] = line.split('|')
        return { hash, date, subject: subject.join('|') }
      })
  } catch {
    return []
  }
}

function main() {
  const items = FILES.map((file) => ({ file, commits: logFor(file) }))
  const payload = { generatedAt: new Date().toISOString(), items }
  mkdirSync(dirname(outFile), { recursive: true })
  writeFileSync(outFile, JSON.stringify(payload))
  const total = items.reduce((sum, item) => sum + item.commits.length, 0)
  console.log(`[code-history] ${FILES.length} 个文件 / ${total} 条提交 → web/dist/code-history.json`)
}

main()
