import JSZip from 'jszip'

// 文章导出：文件名清洗（与后端 exportFilename 同规则）+ ZIP 打包（正文 Markdown + 封面 PNG）。
// 纯函数部分可单测；download 只在浏览器执行。

export function sanitizeFilename(title) {
  const trimmed = String(title || '').trim()
  if (!trimmed) return 'untitled'
  const cleaned = trimmed.replace(/[/\\:*?"<>|\n]/g, '-')
  const chars = Array.from(cleaned)
  const clipped = chars.length > 60 ? chars.slice(0, 60).join('') : cleaned
  return clipped.replace(/^[ .]+|[ .]+$/g, '')
}

// 把正文包成带 frontmatter 的 Markdown，与后端导出口径接近。
export function buildMarkdown(doc) {
  const title = doc?.title || ''
  const lines = ['---', `title: "${String(title).replace(/"/g, '\\"')}"`, `kind: ${doc?.kind || 'article'}`, '---', '', `# ${title}`, '']
  lines.push(doc?.content || '')
  return lines.join('\n')
}

// 打包 zip：article.md + cover.png（封面可能拿不到，则只放 md）。
export async function buildArchive(doc, { coverBlob = null } = {}) {
  const zip = new JSZip()
  const name = sanitizeFilename(doc?.title)
  zip.file(`${name}.md`, buildMarkdown(doc))
  if (coverBlob) zip.file('cover.png', coverBlob)
  return zip.generateAsync({ type: 'blob' })
}

export function downloadBlob(blob, filename) {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  // 延迟释放，避免部分浏览器下载尚未开始就失效。
  setTimeout(() => URL.revokeObjectURL(url), 4000)
}

export async function fetchCoverBlob(seed, kind = 'article') {
  try {
    const res = await fetch(`/api/art/cover.png?seed=${encodeURIComponent(seed)}&kind=${encodeURIComponent(kind)}`)
    if (!res.ok) return null
    return await res.blob()
  } catch {
    return null
  }
}

export async function exportZip(doc) {
  const cover = await fetchCoverBlob(doc.id ?? doc.title, doc.kind || 'article')
  const blob = await buildArchive(doc, { coverBlob: cover })
  downloadBlob(blob, `${sanitizeFilename(doc.title)}.zip`)
}
