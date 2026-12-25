import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { api } from '../api/client'

// 侧栏、抽屉、篇末翻页共享服务端已排好的公开篇目。seriesOrder 可能有空号或并列。
export function useArticleSequence(doc, seriesTotal, showSeries) {
  const seriesItems = ref(null)
  const seriesError = ref(false)
  const timeline = ref(null)
  const pager = ref(null)
  const published = computed(() => doc.value && doc.value.status !== 'draft')
  const inSeries = computed(() => published.value && !!doc.value.series && seriesTotal.value > 1)
  const index = computed(() => seriesItems.value?.findIndex(item => item.id === doc.value.id) ?? -1)
  const position = computed(() => index.value >= 0 ? index.value + 1 : doc.value?.seriesOrder)
  const count = computed(() => seriesItems.value?.length || seriesTotal.value)
  const hasSeriesRail = computed(() => Boolean(showSeries.value) && !seriesError.value)
  const prevArticle = computed(() => inSeries.value ? seriesItems.value?.[index.value - 1] : timeline.value?.prev)
  const nextArticle = computed(() => inSeries.value ? seriesItems.value?.[index.value + 1] : timeline.value?.next)

  let fetching = false
  const controller = new AbortController()
  onBeforeUnmount(() => controller.abort())

  async function loadSeries() {
    if (fetching || seriesItems.value || !doc.value?.series) return
    fetching = true
    seriesError.value = false
    try {
      const { items } = await api.get(`/series/${doc.value.series.id}`, {}, { signal: controller.signal })
      if (!items?.some(item => item.id === doc.value.id)) {
        seriesError.value = true
        return
      }
      seriesItems.value = items
    } catch {
      seriesError.value = true
    } finally {
      fetching = false
    }
  }

  // 每篇文章独立挂载。无合集和单篇合集仍按发布时间翻页。
  watch(published, async ready => {
    if (!ready || inSeries.value) return
    try {
      timeline.value = await api.get(`/docs/${doc.value.id}/neighbors`, {}, { signal: controller.signal })
    } catch {
      timeline.value = null
    }
  }, { flush: 'post' })

  // 小屏首屏只需要题头中的序号，展开合集或接近篇末时才取篇目。
  watch([showSeries, pager], ([wide, anchor], _, onCleanup) => {
    if (wide) {
      loadSeries()
      return
    }
    if (!inSeries.value || !anchor || seriesItems.value) return
    const observer = new IntersectionObserver(entries => {
      if (!entries.some(entry => entry.isIntersecting)) return
      observer.disconnect()
      loadSeries()
    }, { rootMargin: '400px 0px' })
    observer.observe(anchor)
    onCleanup(() => observer.disconnect())
  }, { flush: 'post' })

  return { seriesItems, seriesError, hasSeriesRail, inSeries, position, count,
    prevArticle, nextArticle, pager, loadSeries }
}
