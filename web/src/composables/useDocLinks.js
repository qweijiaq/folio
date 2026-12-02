import { ref } from 'vue'
import { api } from '../api/client'

let cache = null
let pending = null
// 失效代数：invalidate 后在途请求的结果不再写入缓存，避免旧数据回填。
let epoch = 0

export function invalidateDocLinks() {
  epoch += 1
  cache = null
  pending = null
}

export function useDocLinks() {
  const linkMap = ref(cache || {})

  async function loadDocLinks() {
    if (cache) {
      linkMap.value = cache
      return cache
    }
    if (!pending) {
      const generation = epoch
      pending = api
        .get('/doc-links')
        .then((data) => {
          const map = {}
          for (const item of data.items || []) {
            if (!item?.title) continue
            map[item.title.trim().toLowerCase()] = item
          }
          if (generation === epoch) cache = map
          return map
        })
        .catch(() => null)
        .finally(() => {
          if (pending === settled) pending = null
        })
      const settled = pending
    }
    const map = await pending
    if (map) linkMap.value = map
    return map
  }

  return { linkMap, loadDocLinks }
}
