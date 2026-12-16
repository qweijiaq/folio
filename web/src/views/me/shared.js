// 「我的空间」各面板共享工具（与原 Me.vue 内联实现一致）。
import { kindDetailPath } from '../../utils/kinds'

// docHref 生成文档在站点内的访问路径。
export function docHref(doc) {
  // 资源型 kind 没有单篇详情页：统一回落到各自的列表页（问答）。
  return kindDetailPath(doc.kind, doc.id)
}
