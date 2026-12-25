import footnote from 'markdown-it-footnote'
import deflist from 'markdown-it-deflist'
import mark from 'markdown-it-mark'
import sub from 'markdown-it-sub'
import sup from 'markdown-it-sup'

const labels = { NOTE: '说明', TIP: '提示', IMPORTANT: '重要', WARNING: '警告', CAUTION: '注意' }

// 提示符号使用固定几何图形，文字标签保留完整语义。
const symbols = {
  NOTE: 'M10 2h4v4h-4zM10 9h4v13h-4z',
  TIP: 'M5 3h16v16h-3.5V9L5 21.5 2.5 19 15 6.5H5z',
  IMPORTANT: 'M10.3 1h3.4v8.1l7-4 1.7 2.9-7 4 7 4-1.7 2.9-7-4V23h-3.4v-8.1l-7 4L1.6 16l7-4-7-4 1.7-2.9 7 4z',
  WARNING: 'M12 1 24 22H0zM10.6 8v7h2.8V8zM10.6 17v2.8h2.8V17z',
  CAUTION: 'M7 1h10l6 6v10l-6 6H7l-6-6V7zM6 10.5v3h12v-3z'
}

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
  open.meta = { title: title[1].trim().replace(/\\([._-])/g, '$1'), expanded: !!match[1] }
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

// 标点紧挨下一个汉字时，默认规则会把 ** 当成另一处开头。
// 只校正解析器认出的双星号，代码、转义与嵌套格式仍由原规则处理。
function chineseStrong(state) {
  function pair(delimiters) {
    for (let i = 0; i < delimiters.length - 1; i++) {
      const first = delimiters[i]
      if (first.marker !== 42 || first.length !== 2) continue
      const last = delimiters[i + 1]
      if (last.token !== first.token + 1 || last.marker !== first.marker) continue
      const before = state.tokens[first.token - 1]
      const after = state.tokens[last.token + 1]
      if (before?.type === 'text' && after?.type === 'text' &&
          /[。！？；：，）】」』》”’]$/u.test(before.content) && /^\p{Script=Han}/u.test(after.content)) {
        first.close = last.close = true
      }
      i++
    }
  }
  pair(state.delimiters)
  for (const meta of state.tokens_meta) if (meta?.delimiters) pair(meta.delimiters)
}

// 只提取已有的短标题，普通句子里的冒号保持原样。
const noteHeading = /^(?:\*\*([\p{Script=Han}]{2,9})\*\*|(原书说明|原书提醒|原书提示|原书的?核心结论|真实案例|说明|提示|注意|警告|重要))[：:][ \t]*/u

export function markdownExtensions(md) {
  md.inline.ruler2.before('balance_pairs', 'chinese_strong', chineseStrong)
  md.use(footnote).use(deflist).use(mark).use(sub).use(sup)
  // ^[行内脚注] 与已有的 ^^[作者批注] 冲突，仅启用标准命名脚注。
  md.inline.ruler.disable('footnote_inline')
  // 句中提到的旁批语法保持字面量，不能被上标规则吞掉一半。
  md.inline.ruler.before('sup', 'annotation_marker', (state, silent) => {
    if (!state.src.startsWith('^^[', state.pos)) return false
    if (!silent) state.pending += '^^'
    state.pos += 2
    return true
  })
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

  md.core.ruler.before('inline', 'markdown_labels', ({ tokens, env }) => {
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
        block.meta = { alertType: type }
        text.content = text.content.slice(alert[0].length)
        const label = env.articleNotes && noteHeading.exec(text.content)
        if (label) {
          block.meta.heading = label[1] || label[2]
          block.attrSet('aria-label', labels[type])
          text.content = text.content.slice(label[0].length)
        }
        // 提示名后可能直接开始列表或代码，此时不留下空白段落。
        if (!text.content && tokens[i + 3]?.type === 'paragraph_close') {
          tokens[i + 1].hidden = true
          tokens[i + 3].hidden = true
        }
      }
    })
  })
  md.renderer.rules.blockquote_open = (tokens, i, options, env, self) => {
    const type = tokens[i].meta?.alertType
    const open = self.renderToken(tokens, i, options)
    if (!type) return open
    const icon = `<svg aria-hidden="true" viewBox="0 0 24 24" fill="currentColor" fill-rule="evenodd"><path d="${symbols[type]}"/></svg>`
    const heading = tokens[i].meta.heading || labels[type]
    return open + `<strong class="md-alert-title">${icon}${md.utils.escapeHtml(heading)}</strong>`
  }
  md.renderer.rules.list_item_open = (tokens, i, options, env, self) => {
    const done = tokens[i].attrGet('data-complete')
    return self.renderToken(tokens, i, options) + (done === null ? '' :
      `<span class="md-task-box" role="img" aria-label="${done === 'true' ? '已完成' : '未完成'}"></span>`)
  }
}
