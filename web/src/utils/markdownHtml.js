import DOMPurify from 'dompurify'

// 仅允许正文语义；不接受样式、应用类名、表单、嵌入内容或可执行属性。
const inline = 'a abbr b br cite code del em i ins kbd mark q ruby rp rt s samp small span strong sub sup time u var wbr img'.split(' ')
const blocks = 'article aside blockquote caption col colgroup dd div dl dt figcaption figure footer h1 h2 h3 h4 h5 h6 header hr li main ol p pre section table tbody td tfoot th thead tr ul'.split(' ')
const options = {
  ALLOWED_TAGS: [...inline, ...blocks],
  ALLOWED_ATTR: ['href', 'src', 'alt', 'title', 'colspan', 'rowspan', 'scope', 'start', 'datetime', 'lang', 'dir'],
  ALLOW_DATA_ATTR: false,
  ALLOW_ARIA_ATTR: false
}

export function installHtml(md) {
  const escape = md.utils.escapeHtml
  function clean(source, isInline = false) {
    if (!DOMPurify.isSupported) return escape(source)
    const tag = /^<(\/?)([a-z][\w-]*)\b/i.exec(source)
    if (tag && !options.ALLOWED_TAGS.includes(tag[2].toLowerCase())) return escape(source)
    if (isInline && tag?.[1]) return '</' + tag[2].toLowerCase() + '>'
    const fragment = DOMPurify.sanitize(source, { ...options, RETURN_DOM_FRAGMENT: true })
    for (const node of fragment.querySelectorAll('[href], [src]')) {
      for (const attr of ['href', 'src']) {
        const url = node.getAttribute(attr)
        if (!url) continue
        if ((attr === 'src' && node.tagName !== 'IMG') || (attr === 'href' && node.tagName !== 'A') ||
            !md.validateLink(url) || /^(?:data|blob):/i.test(url.trim())) node.removeAttribute(attr)
      }
      if (/^https?:/i.test(node.getAttribute('href') || '')) {
        node.target = '_blank'
        node.rel = 'noopener noreferrer'
      }
    }
    const container = document.createElement('div')
    container.append(fragment)
    const result = container.innerHTML
    return isInline ? result.replace(/<\/[a-z0-9]+>$/i, '') : result
  }
  md.renderer.rules.html_inline = (tokens, i) => clean(tokens[i].content, true)
  md.renderer.rules.html_block = (tokens, i) => clean(tokens[i].content)
  return clean
}
