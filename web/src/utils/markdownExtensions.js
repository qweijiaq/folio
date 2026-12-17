import footnote from 'markdown-it-footnote'
import deflist from 'markdown-it-deflist'
import mark from 'markdown-it-mark'
import sub from 'markdown-it-sub'
import sup from 'markdown-it-sup'

const labels = { NOTE: '说明', TIP: '提示', IMPORTANT: '重要', WARNING: '警告', CAUTION: '注意' }

// 只认独立的 details 块。标题按纯文本转义，正文交回同一条 Markdown 解析链。
function disclosure(state, start, end, silent) {
  const line = i => state.src.slice(state.bMarks[i] + state.tShift[i], state.eMarks[i]).trimEnd()
  const match = /^<details( open)?>\s*(.*)$/i.exec(line(start))
  if (!match || state.sCount[start] - state.blkIndent >= 4) return false
  let body = start + 1
  const summary = match[2] || (body < end && line(body++))
  const title = /^<summary>(.*?)<\/summary>(.*)$/i.exec(summary)
  if (!title || !title[1].trim()) return false
  const compact = title[2].match(/^\s*(.*?)<\/details>$/i)
  if (!compact && title[2].trim()) return false
  let stop = body
  if (!compact) {
    let depth = 1
    let fence = ''
    for (; stop < end; stop++) {
      const text = line(stop)
      if (text && state.sCount[stop] < state.blkIndent) return false
      if (fence) {
        if (text.startsWith(fence) && !text.replaceAll(fence[0], '')) fence = ''
        continue
      }
      fence = text.match(/^(?:`{3,}|~{3,})/)?.[0] || ''
      if (/^<details(?: open)?>/i.test(text) && !/<\/details>$/i.test(text)) depth++
      if (/^<\/details>$/i.test(text) && --depth === 0) break
    }
    if (stop >= end) return false
  }
  if (silent) return true
  const open = state.push('fold_open', 'div', 1)
  open.meta = { title: title[1].trim(), expanded: !!match[1] }
  if (compact) {
    const text = state.push('inline', '', 0)
    text.content = compact[1]
    text.children = []
  } else {
    const limit = state.lineMax
    state.lineMax = stop
    state.md.block.tokenize(state, body, stop)
    state.lineMax = limit
  }
  state.push('fold_close', 'div', -1)
  state.line = compact ? body : stop + 1
  return true
}

export function markdownExtensions(md) {
  md.use(footnote).use(deflist).use(mark).use(sub).use(sup)
  // ^[行内脚注] 与已有的 ^^[作者批注] 冲突，仅启用标准命名脚注。
  md.inline.ruler.disable('footnote_inline')
  md.renderer.rules.footnote_block_open = () =>
    '<section class="footnotes" aria-label="脚注"><strong>脚注</strong><ol class="footnotes-list">'
  const backref = md.renderer.rules.footnote_anchor
  md.renderer.rules.footnote_anchor = (tokens, i, ...args) => {
    const { id, subId } = tokens[i].meta
    tokens[i].attrSet('aria-label', `返回脚注 ${id + 1} 的第 ${(subId || 0) + 1} 处引用`)
    return backref(tokens, i, ...args)
  }
  md.renderer.rules.footnote_caption = (tokens, i) => String(tokens[i].meta.id + 1)
  md.block.ruler.before('html_block', 'fold', disclosure, { alt: ['paragraph', 'blockquote'] })
  md.renderer.rules.fold_open = (tokens, i, options, env) => {
    const { title, expanded } = tokens[i].meta
    const id = 'fold-' + env.docId + '-' + i
    return `<div class="md-fold"><button class="md-fold-toggle" type="button" aria-expanded="${expanded}" aria-controls="${id}">${md.utils.escapeHtml(title)}</button><div class="md-fold-body" id="${id}"${expanded ? '' : ' hidden'}>`
  }
  md.renderer.rules.fold_close = () => '</div></div>\n'

  md.core.ruler.before('inline', 'markdown_labels', ({ tokens }) => {
    tokens.forEach((block, i) => {
      const text = tokens[i + 2]
      if (tokens[i + 1]?.type !== 'paragraph_open' || text?.type !== 'inline') return
      if (block.type === 'list_item_open') {
        const task = /^\[([ xX])\][ \t]+/.exec(text.content)
        if (!task) return
        block.attrJoin('class', 'md-task')
        block.attrSet('data-complete', String(task[1] !== ' '))
        text.content = text.content.slice(task[0].length)
      }
      if (block.type === 'blockquote_open') {
        const alert = /^\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\][ \t]*(?:\n|$)/i.exec(text.content)
        if (!alert) return
        const type = alert[1].toUpperCase()
        block.attrJoin('class', 'md-alert md-alert-' + type.toLowerCase())
        block.meta = { label: labels[type] }
        text.content = text.content.slice(alert[0].length)
      }
    })
  })
  md.renderer.rules.blockquote_open = (tokens, i, options, env, self) => {
    const label = tokens[i].meta?.label
    return self.renderToken(tokens, i, options) + (label ? `<strong class="md-alert-title">${label}</strong>` : '')
  }
  md.renderer.rules.list_item_open = (tokens, i, options, env, self) => {
    const done = tokens[i].attrGet('data-complete')
    return self.renderToken(tokens, i, options) + (done === null ? '' :
      `<span class="md-task-box" role="img" aria-label="${done === 'true' ? '已完成' : '未完成'}"></span>`)
  }
}
