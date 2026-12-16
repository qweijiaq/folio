import { api } from './client'

// 两个搜索入口共用相关度、过滤条件与分页协议。
export function searchContent({ q, tag, kind, page = 1, pageSize = 5 }, signal) {
  return api.get('/search', {
    q: q?.trim() || undefined,
    tag: tag || undefined,
    kind: kind === 'all' ? undefined : kind,
    page, pageSize
  }, { signal })
}
