// 只识别书名、开篇书目和题头互相吻合的文章。原稿仍用于写作、复制、搜索和导出。
export function readingGuide(doc) {
  if (doc?.kind !== 'article' || !doc.title) return null
  const opening = /^(## 开篇导读[ \t]*\r?\n(?:[ \t]*\r?\n)+)\*\*(《[^\n》]+》)(全景精读[：:][^\n]+)\*\*[ \t]*\r?\n(?=\s*[-*] 原书[：:])/.exec(doc.content)
  if (!opening) return null
  const [, intro, title, subtitle] = opening
  // 同一本书的题头和导读偶有副标题差异，原题保留在可展开的摘要中。
  const headline = doc.title.startsWith('《') ? doc.title : '《' + doc.title
  if (!headline.startsWith(title + '全景精读')) return null
  return {
    title, subtitle: headline.slice(title.length),
    variant: headline !== title + subtitle ? title + subtitle : '',
    source: intro + doc.content.slice(opening[0].length)
  }
}

// 复用已经转义和排好链接的行内内容。非标准列表原样返回。
export function typesetBibliography(html) {
  const opening = /^(<h2>开篇导读<\/h2>\s*)<ul>\s*/.exec(html)
  if (!opening) return html
  const end = html.indexOf('</ul>', opening[0].length)
  if (end === -1) return html
  const entries = html.slice(opening[0].length, end).trim().split('\n').map(row =>
    /^<li>(原书|作者|出版|原书结构|技术基线|适合读者)[：:]\s*(.+)<\/li>$/.exec(row))
  if (entries.length < 3 || entries.some(item => !item)) return html
  const facts = entries.map(([, label, value]) => '<dt>' + label + '</dt><dd>' + value + '</dd>')
  return opening[1] + '<dl class="book-facts">' + facts.join('') + '</dl>' + html.slice(end + 5)
}

// 大纲只收起二级章节的下属小节。没有上级的节也必须可以到达。
export function outlineGroups(items) {
  const groups = []
  for (const item of items) {
    const last = groups.at(-1)
    if (item.level === 3 && last?.heading.level === 2) last.children.push(item)
    else groups.push({ heading: item, children: [] })
  }
  return groups
}
