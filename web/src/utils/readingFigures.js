// 只解析两种声明式图例。输入不完整时保留代码块，便于作者继续编辑。
export function parseFigure(lang, source, caption) {
  if (lang !== 'folio-steps' && lang !== 'folio-compare') return null
  const lines = source.trim().split('\n').map(line => line.trim()).filter(Boolean)
  if (lang === 'folio-steps') {
    if (lines.length < 2 || lines.length > 5) return null
    const steps = []
    for (const line of lines) {
      const bar = line.indexOf('|')
      const label = line.slice(0, bar).trim()
      const detail = line.slice(bar + 1).trim()
      if (bar < 1 || !label || !detail || [...label].length > 12) return null
      steps.push({ label, detail })
    }
    return { kind: 'steps', steps, caption }
  }
  if (lines.length !== 2) return null
  const images = []
  for (const line of lines) {
    const match = /^!\[([^\]]+)\]\(((?:https?:\/\/|\/(?!\/))[^\s\\<>"]+)\)$/i.exec(line)
    if (!match || !match[1].trim()) return null
    images.push({ alt: match[1].trim(), src: match[2] })
  }
  return { kind: 'compare', images, caption }
}
