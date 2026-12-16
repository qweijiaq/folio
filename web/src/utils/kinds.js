// 内容 kind ↔ 前端路由的唯一映射表。
export const KIND_META = {
  article: { label: '文章', listPath: '/articles', detail: true, hint: '文章按时间排列，出现在文章列表。' },
  doc: { label: '文档', listPath: '/docs', detail: true, hint: '文档可以设置上级，组成左侧目录树。' },
}

// 编辑器里可选的内容类型（顺序即设置栏里的按钮顺序）。
export const WRITABLE_KINDS = ['article', 'doc']
export const SEARCHABLE_KINDS = WRITABLE_KINDS

// kindLabel 给后台列表、浏览记录等展示用中文名；未知 kind 原样返回。
export function kindLabel(kind) {
  return KIND_META[kind]?.label || kind
}

// kindListPath 返回该 kind 的列表页地址。
export function kindListPath(kind) {
  return KIND_META[kind]?.listPath || '/articles'
}

// hasDetailPage 判断该 kind 是否有单篇详情页。
export function hasDetailPage(kind) {
  return Boolean(KIND_META[kind]?.detail)
}

// kindDetailPath 返回一条内容的可访问地址：有详情页走详情，其余回到列表页。
// id 缺省时同样回落列表页，调用方不用额外判空。
export function kindDetailPath(kind, id) {
  if (kind === 'faq') return id ? `/docs/${id}` : '/docs'
  const meta = KIND_META[kind]
  if (!meta) return `/articles/${id}`
  if (meta.detail && id) return `${meta.listPath}/${id}`
  return meta.listPath
}
