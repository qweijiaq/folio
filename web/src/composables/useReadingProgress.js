import { onBeforeUnmount, onMounted, ref } from 'vue'

// useReadingProgress 计算并跟踪当前阅读进度。
export function useReadingProgress(selector = '.prose') {
  const progress = ref(0)
  const activeId = ref('')
  let frame = 0
  // 标题集合只在内容装载后重建：滚动时不再每次 querySelectorAll 全页标题。
  let headings = null
  let cachedSelector = ''

  // collectHeadings 收集正文标题用于进度锚点。
  function collectHeadings() {
    if (cachedSelector !== selector) {
      cachedSelector = selector
      headings = null
    }
    if (headings && headings.length && headings[0].isConnected) return headings
    headings = Array.from(document.querySelectorAll(`${selector} h1[id], ${selector} h2[id], ${selector} h3[id]`))
    return headings
  }

  // measure 根据滚动位置更新阅读进度与当前章节。
  function measure() {
    frame = 0
    const scrollable = document.documentElement.scrollHeight - window.innerHeight
    progress.value = scrollable > 0 ? Math.min(100, Math.max(0, (window.scrollY / scrollable) * 100)) : 0

    const list = collectHeadings()
    let current = list[0]?.id || ''
    for (const heading of list) {
      if (heading.getBoundingClientRect().top <= 150) current = heading.id
      else break
    }
    if (activeId.value !== current) activeId.value = current
  }

  // 滚动/窗口变化：同一帧内多次事件只量一次，标题缓存继续复用。
  function schedule() {
    if (frame) return
    frame = window.requestAnimationFrame(measure)
  }

  // 内容装载或重渲染后显式调用：丢弃旧标题集合，下一帧重新采集。
  function refresh() {
    headings = null
    schedule()
  }

  onMounted(() => {
    window.addEventListener('scroll', schedule, { passive: true })
    window.addEventListener('resize', schedule)
    refresh()
  })

  onBeforeUnmount(() => {
    window.removeEventListener('scroll', schedule)
    window.removeEventListener('resize', schedule)
    if (frame) window.cancelAnimationFrame(frame)
    frame = 0
    headings = null
  })

  return { progress, activeId, refresh }
}
