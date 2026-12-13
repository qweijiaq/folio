import { ref } from 'vue'
import { api } from '../api/client'
import { toastError } from '../stores/toast'
import { useGuardedAsync } from './useRequest'

// 等新一页返回再替换列表。连续翻页时，只有最后一次请求可以更新内容和页码。
export function usePagedResources(path, page, pageSize, changePage, filters = () => ({})) {
  const items = ref([])
  const total = ref(0)
  const loading = ref(true)
  const { run } = useGuardedAsync()

  async function load() {
    loading.value = true
    const { stale, value, error } = await run(({ signal }) =>
      api.get(path, { ...filters(), page: page.value, pageSize }, { signal })
    )
    if (stale) return
    loading.value = false
    if (error) return toastError(error)
    total.value = value.total || 0
    const last = Math.ceil(total.value / pageSize)
    if (!value.items?.length && last > 0 && page.value > last) {
      changePage(last)
      return
    }
    items.value = value.items || []
  }

  return { items, total, loading, load }
}
