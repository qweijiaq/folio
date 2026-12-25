import { onBeforeUnmount, onMounted, ref, watch } from 'vue'

// 文章和知识库共用。标签、翻页、讨论区的长度不影响阅读进度。
export function useReadingProgress(toc) {
  const progress = ref(0)
  const activeId = ref('')
  let frame = 0
  let observer
  let body
  let headings = []

  function measure() {
    frame = 0
    if (!body?.isConnected) {
      body = document.querySelector('.prose-sheet > .prose')
      if (!body) {
        progress.value = 0
        activeId.value = ''
        return
      }
      observer?.observe(body)
      observer?.observe(body.parentElement)
      headings = Array.from(body.querySelectorAll('h1[id], h2[id], h3[id]'))
    }

    // 正文末行到达视口底端即读完。整篇已在首屏内时不显示进度。
    const end = window.scrollY + body.getBoundingClientRect().bottom - window.innerHeight
    progress.value = end <= 0 ? 0 : Math.min(100, Math.max(0, window.scrollY / end * 100))

    let current = ''
    const atBottom = window.scrollY > 0 && window.scrollY + window.innerHeight >= document.documentElement.scrollHeight - 1
    for (const heading of headings) {
      if (!heading.getClientRects().length) continue
      if (!current || atBottom || heading.getBoundingClientRect().top <= 150) current = heading.id
      else break
    }
    activeId.value = current
  }

  function schedule() {
    if (!frame) frame = window.requestAnimationFrame(measure)
  }

  // 正文切换时重建标题缓存。图片、折叠段、字号和行宽变化只需重新测量。
  function refresh() {
    observer?.disconnect()
    body = null
    headings = []
    schedule()
  }

  // 双链索引返回后 Markdown 会更新同一个容器内的标题节点。
  watch(toc, refresh, { flush: 'post' })
  onMounted(() => {
    observer = new ResizeObserver(schedule)
    window.addEventListener('scroll', schedule, { passive: true })
    window.addEventListener('resize', schedule)
    refresh()
  })

  onBeforeUnmount(() => {
    observer?.disconnect()
    window.removeEventListener('scroll', schedule)
    window.removeEventListener('resize', schedule)
    if (frame) window.cancelAnimationFrame(frame)
  })

  return { progress, activeId, refresh }
}
