// 「我的空间」各面板共享工具（与原 Me.vue 内联实现一致）。

export function docHref(doc) {
  return `/${doc.kind === 'doc' ? 'docs' : 'articles'}/${doc.id}`
}
