// 学习路径的纯逻辑：把合集里的文章排成有顺序的路径，估算阅读时长。
// 字数用标题+摘要估算（列表接口不下发正文），按约 300 字/分钟，文案里标注「约」。

export function estimateMinutes(doc) {
  const text = `${doc?.title || ''}${doc?.abstract || ''}`
  const length = Array.from(text).length
  return Math.max(1, Math.round(length / 300) || 1)
}

// buildPath 保持后端给出的顺序（series_order → 发布时间），附加序号与估算时长。
export function buildPath(items) {
  const list = Array.isArray(items) ? items : []
  return list.map((doc, index) => ({
    ...doc,
    order: index + 1,
    minutes: estimateMinutes(doc)
  }))
}

// 已读判断：history 里是否有该文章 id。兼容 { id } / { docID } / { doc: { id } } 三种形状。
export function isRead(docId, history) {
  if (!Array.isArray(history)) return false
  const target = Number(docId)
  return history.some((item) => {
    const id = Number(item?.id ?? item?.docID ?? item?.docId ?? item?.doc?.id)
    return id === target
  })
}
