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

// 站内预览画布（CoverImage 经 defineExpose 暴露的 toBlob）→ PNG Blob。
// 导出必须与用户看到的预览同源：服务端 /api/art/cover.png 是极简索引卡，不含标题/摘要/标签。
// 画布尚未绘制、被跨域污染或环境不支持 toBlob 时返回 null，由调用方回退。
export async function blobFromCanvas(target, type = 'image/png') {
  if (!target || typeof target.toBlob !== 'function') return null
  try {
    const blob = await target.toBlob(type)
    return blob || null
  } catch {
    return null
  }
}

// 降级：拿不到预览画布时退回服务端生成的极简封面。
export async function fetchCoverBlob(seed, kind = 'article') {
  try {
    const res = await fetch(`/api/art/cover.png?seed=${encodeURIComponent(seed)}&kind=${encodeURIComponent(kind)}`)
    if (!res.ok) return null
    return await res.blob()
  } catch {
    return null
  }
}

// 只负责产出 zip（封面优先取预览画布，取不到才回退服务端），便于单测。
export async function buildExportBlob(doc, { coverSource = null } = {}) {
  let cover = await blobFromCanvas(coverSource)
  if (!cover) cover = await fetchCoverBlob(doc?.id ?? doc?.title, doc?.kind || 'article')
  return buildArchive(doc, { coverBlob: cover })
}

export async function exportZip(doc, options = {}) {
  const blob = await buildExportBlob(doc, options)
  downloadBlob(blob, `${sanitizeFilename(doc?.title)}.zip`)
  return blob
}
