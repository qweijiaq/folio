// 已读判断：history 里是否有该文章 id。兼容 { id } / { docID } / { doc: { id } } 三种形状。
export function isRead(docId, history) {
  if (!Array.isArray(history)) return false
  const target = Number(docId)
  return history.some((item) => {
    const id = Number(item?.id ?? item?.docID ?? item?.docId ?? item?.doc?.id)
    return id === target
  })
}


// seriesProgress 汇总合集阅读进度：已读数、总篇数、下一篇该读哪篇。
// 没读过时从第一篇开始；全部读完时 nextId 回到第一篇（从头再读）。
export function seriesProgress(items, history) {
  const list = Array.isArray(items) ? items : []
  const total = list.length
  let read = 0
  let next = null
  for (const item of list) {
    if (isRead(item.id, history)) {
      read++
    } else if (!next) {
      next = item
    }
  }
  return {
    total,
    read,
    allRead: total > 0 && read === total,
    nextId: next ? next.id : list[0]?.id ?? null,
    nextTitle: next ? next.title : list[0]?.title ?? ''
  }
}
