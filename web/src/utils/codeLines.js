// 仅处理 highlight.js 已转义的输出。跨行注释、字符串的 span 需在换行处闭合并重新打开。
export function codeLines(html, ranges) {
  if (!ranges) return html
  const lines = html.split('\n')
  const marked = new Uint8Array(lines.length + 1)
  for (const part of ranges.split(',', 100)) {
    const [first, last = first] = part.trim().split('-').map(Number)
    if (first > 0 && first <= last && first <= lines.length) marked.fill(1, first, Math.min(last + 1, marked.length))
  }
  const stack = []
  return lines.map((line, i) => {
    if (!line && i === lines.length - 1) return ''
    const start = stack.join('')
    for (const [tag] of line.matchAll(/<span\b[^>]*>|<\/span>/g)) {
      if (tag === '</span>') stack.pop()
      else stack.push(tag)
    }
    const cls = marked[i + 1] ? 'code-line is-marked' : 'code-line'
    return `<span class="${cls}">${start}${line}${'</span>'.repeat(stack.length)}</span>`
  }).join('\n')
}
