// Git 贡献热力图的纯逻辑：日期计数与 7×52 周格排布。
// 计数来自构建期 scripts/git-heatmap.mjs 的 git log 输出，运行时只读 JSON。
// 坐标计算与 DOM 无关，node 环境可直接单测（同输入同输出）。

// 只取 "YYYY-MM-DD" 前缀：git log --date=short 的原始行可能带时区尾巴。
export function countDates(logText) {
  const days = {}
  for (const line of String(logText || '').split('\n')) {
    const match = line.match(/^(\d{4}-\d{2}-\d{2})/)
    if (!match) continue
    const date = match[1]
    days[date] = (days[date] || 0) + 1
  }
  return days
}

// 提交次数 → 四档（规格 0 / 1 / 3 / 6+）。返回 0–3。
export function levelOf(count) {
  const n = Number(count) || 0
  if (n >= 6) return 3
  if (n >= 3) return 2
  if (n >= 1) return 1
  return 0
}

function isoDate(date) {
  const y = date.getFullYear()
  const m = String(date.getMonth() + 1).padStart(2, '0')
  const d = String(date.getDate()).padStart(2, '0')
  return `${y}-${m}-${d}`
}

// 本地日期加减天：不用 Date 的时区字符串，避免跨时区把日期挪一天。
function addDays(date, delta) {
  const next = new Date(date.getFullYear(), date.getMonth(), date.getDate() + delta)
  return next
}

// buildWeeks 生成 52 列 × 7 行（周日起始，与 GitHub 口径一致）。
// 最右列包含 today 所在的那一周；缺日补零，跨年自然由 Date 处理。
export function buildWeeks(days, today = new Date()) {
  const counts = days || {}
  const end = new Date(today.getFullYear(), today.getMonth(), today.getDate())
  const endSunday = addDays(end, -end.getDay())
  const startSunday = addDays(endSunday, -51 * 7)
  const weeks = []
  let total = 0
  for (let w = 0; w < 52; w += 1) {
    const cells = []
    for (let d = 0; d < 7; d += 1) {
      const date = addDays(startSunday, w * 7 + d)
      const key = isoDate(date)
      const future = date > end
      const count = future ? 0 : counts[key] || 0
      if (!future) total += count
      cells.push({ date: key, count, level: future ? -1 : levelOf(count), future })
    }
    weeks.push(cells)
  }
  return { weeks, total, from: isoDate(startSunday), to: isoDate(end) }
}
