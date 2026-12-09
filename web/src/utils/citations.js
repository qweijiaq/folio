// 引用锚点的前端约定：AI 回答里的 [n] 与证据列表第 n 项共用同一套 id。
// 编号来自服务端 prompt（qaContextBlock 按 sources 顺序打 [1]、[2]…），
// 因此 sources[i] 对应 #cite-{i+1}。

export const CITE_PREFIX = 'cite-'

// 第 n 条证据条目的 DOM id。
export function citeId(n) {
  return `${CITE_PREFIX}${n}`
}

// 引用标号对应的锚点地址。
export function citeHref(n) {
  return `#${citeId(n)}`
}

// FAQ 没有单篇详情页，服务端给所有问答统一下发 /faq（历史值）。
// 问答列表页已下线：引用改为跳搜索页并按标题定位那一问。
export function sourceUrl(source) {
  if (!source) return ''
  const url = String(source.url || '')
  if (source.kind === 'faq' && (!url || url === '/faq')) {
    const title = String(source.title || '').trim()
    return title ? `/search?q=${encodeURIComponent(title)}` : '/search'
  }
  return url
}

// 从回答正文里收集被引用到的编号（去重、升序），用于给未引用的证据做弱化。
export function citedNumbers(text) {
  const found = new Set()
  const pattern = /\[(\d{1,3})\]/g
  let match
  while ((match = pattern.exec(String(text || '')))) {
    const n = Number(match[1])
    if (n > 0) found.add(n)
  }
  return [...found].sort((a, b) => a - b)
}
