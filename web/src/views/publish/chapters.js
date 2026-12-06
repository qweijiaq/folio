// 发布助手的章节/上级文档纯逻辑：自然序排序、逐章审校目标、上级状态校验。
// 抽成独立模块便于 vitest 覆盖（插件面板与壳层共用）。

// 把文件名拆成「文本 / 数字」片段，用于自然序比较。
function nameTokens(value) {
  return String(value || '')
    .toLowerCase()
    .split(/(\d+)/)
    .filter((part) => part !== '')
}

// 章节名自然序：chapters/2.md 排在 chapters/10.md 前面。
// 直接 localeCompare 是字典序，"10" 会跑到 "2" 之前，整本书的章序就乱了。
export function compareChapterNames(a, b) {
  const left = nameTokens(a)
  const right = nameTokens(b)
  const length = Math.min(left.length, right.length)
  for (let i = 0; i < length; i += 1) {
    const x = left[i]
    const y = right[i]
    const xNum = /^\d+$/.test(x)
    const yNum = /^\d+$/.test(y)
    if (xNum && yNum) {
      const diff = Number(x) - Number(y)
      if (diff !== 0) return diff
      // 数值相同（2 与 02）时短的在前，保持稳定顺序。
      if (x.length !== y.length) return x.length - y.length
      continue
    }
    if (xNum !== yNum) {
      // 数字片段排在文本片段前：chapters/1.md 先于 chapters/cover.md。
      return xNum ? -1 : 1
    }
    const diff = x.localeCompare(y)
    if (diff !== 0) return diff
  }
  return left.length - right.length
}

// 章节条目按文件名自然序排序（不改动入参）。
export function sortChapterEntries(entries) {
  return [...(entries || [])].sort((a, b) => compareChapterNames(a?.name, b?.name))
}

// 审校目标：多章节时逐章返回，单篇时返回一条。
// 之前只把 rawMarkdown（= 第一章正文）送去审校，其余章节从未被检查过。
export function reviewTargets(chapters, rawMarkdown) {
  if (Array.isArray(chapters) && chapters.length > 1) {
    return chapters.map((chapter, index) => ({
      index,
      title: String(chapter?.title || `第 ${index + 1} 章`),
      content: String(chapter?.content || '')
    }))
  }
  return [{ index: -1, title: '', content: String(rawMarkdown || '') }]
}

// 上级文档未发布时返回该文档，否则 null。
// 子文档挂在草稿父节点下，读者既看不到父也点不进子，发布就是一次静默失败。
export function unpublishedParent(docs, { autoTree, parentID, rootTitle, sectionTitle }) {
  const list = Array.isArray(docs) ? docs : []
  // /doc-tree 只返回已发布文档（不带 status 字段），/me/docs 才带 status；
  // 缺 status 视为已发布，否则目录树里的正常父节点会被误判成草稿而挡住发布。
  const isPublished = (doc) => !doc?.status || doc.status === 'published'
  if (!autoTree) {
    const parent = list.find((doc) => Number(doc.id) === Number(parentID))
    return parent && !isPublished(parent) ? parent : null
  }
  const title = String(rootTitle || '').trim()
  const root = title ? list.find((doc) => !doc.parentID && sameTitleLoose(doc.title, title)) : null
  if (root && !isPublished(root)) return root
  const section = String(sectionTitle || '').trim()
  if (!section) return null
  const parentOfSection = root?.id
  const target = list.find(
    (doc) =>
      doc.parentID &&
      sameTitleLoose(doc.title, section) &&
      (parentOfSection === undefined ? true : Number(doc.parentID) === Number(parentOfSection))
  )
  return target && !isPublished(target) ? target : null
}

function sameTitleLoose(a, b) {
  return String(a || '').trim().toLowerCase() === String(b || '').trim().toLowerCase()
}

// 上级未发布时的提示文案（禁用发布按钮 + 点击时提示共用）。
export function parentBlockedMessage(doc) {
  if (!doc) return ''
  return `上级文档「${doc.title || `#${doc.id}`}」还没有发布，请先发布它再发布本章`
}
