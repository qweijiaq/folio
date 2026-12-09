// 内容 kind ↔ 前端路由的唯一映射表。
//
// 以前各处各写一套 `kind === 'doc' ? 'docs' : 'articles'`：新增 faq/reading/report
// 之后，这类三元表达式会把资源型内容指向文章详情，渲染成文章样式并写进浏览记录。
// 列表页、详情页守卫、编辑器保存后跳转统一从这里取。
//
// detail 只对 article/doc 成立——问答/书单/报告只有列表页，没有单篇地址，
// 详情守卫遇到它们要回落到各自的列表页。
export const KIND_META = {
  article: { label: '文章', listPath: '/articles', detail: true, hint: '文章按时间排列，出现在文章列表。' },
  doc: { label: '文档', listPath: '/docs', detail: true, hint: '文档可以设置上级，组成左侧目录树。' },
  faq: { label: '问答', listPath: '/search', detail: false, hint: '问答是问题加答案，可在搜索里检索，也会作为站内 AI 的语料。' },
  reading: { label: '书单', listPath: '/reading', detail: false, hint: '书单记录读过的书与看过的片，用 type:book 之类的标签分类。' },
  report: { label: '报告', listPath: '/reports', detail: false, hint: '报告按月或年整理，用 period:2026-12 之类的标签归档。' }
}

// 编辑器里可选的内容类型（顺序即设置栏里的按钮顺序）。
export const WRITABLE_KINDS = ['article', 'doc', 'faq', 'reading', 'report']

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
  const meta = KIND_META[kind]
  if (!meta) return `/articles/${id}`
  if (meta.detail && id) return `${meta.listPath}/${id}`
  return meta.listPath
}
