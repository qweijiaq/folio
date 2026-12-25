function fail(node, message) {
  node.classList.add('rich-error')
  node.setAttribute('title', message)
  node.removeAttribute('aria-busy')
}

async function typeset(nodes, signal) {
  if (!nodes.length) return
  try {
    const [{ default: katex }] = await Promise.all([import('katex'), import('katex/dist/katex.min.css')])
    if (signal.aborted) return
    for (const node of nodes) {
      const source = node.textContent
      try {
        if (source.length > 8000) throw new Error('size')
        const output = katex.renderToString(source, {
          displayMode: node.tagName === 'DIV', trust: false, throwOnError: true,
          maxSize: 12, maxExpand: 500, strict: 'ignore'
        })
        node.innerHTML = output
        node.classList.remove('rich-error')
        node.removeAttribute('title')
        node.removeAttribute('aria-busy')
      } catch {
        fail(node, '公式无法排版，已保留原文')
      }
    }
  } catch {
    nodes.forEach(node => fail(node, '公式加载失败'))
  }
}

function renderImage(worker, source, colors, signal) {
  return new Promise((resolve, reject) => {
    const finish = (image) => {
      clearTimeout(timeout)
      signal.removeEventListener('abort', cancel)
      worker.onmessage = worker.onerror = null
      if (image) resolve(image)
      else reject(new Error('diagram'))
    }
    const cancel = () => finish(null)
    const timeout = setTimeout(cancel, 10000)
    signal.addEventListener('abort', cancel, { once: true })
    worker.onerror = cancel
    worker.onmessage = ({ data }) => {
      if (!data) return cancel()
      const img = new Image()
      const width = Number(data.match(/viewBox="[-\d.]+ [-\d.]+ ([\d.]+)/)?.[1])
      img.style.setProperty('--diagram-width', width ? width + 'px' : '100%')
      img.alt = source.split('\n').find(line => line.trim().startsWith('accTitle:'))?.split(':').slice(1).join(':').trim() || 'Mermaid 图表'
      img.tabIndex = 0
      img.src = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(data)
      img.decode().then(() => finish(img), cancel)
    }
    worker.postMessage({ source, colors })
  })
}

async function diagrams(nodes, signal, cache) {
  if (!nodes.length) return
  const styles = getComputedStyle(nodes[0])
  const token = name => styles.getPropertyValue('--' + name).trim()
  const colors = {
    ink: token('ink'), soft: token('ink-soft'), paper: token('paper'),
    accent: token('accent'), tint: token('surface-2'), font: token('sans')
  }
  let worker
  for (const node of nodes) {
    if (signal.aborted) break
    const source = node.querySelector('pre').textContent
    try {
      // 编辑器每次输入都会重建正文。仅在当前视图内复用最近的图，避免重绘和跨用户缓存。
      const key = colors.paper + source
      let image = cache.get(key)?.cloneNode()
      if (!image) {
        worker ||= new Worker(new URL('./diagramWorker.js', import.meta.url), { type: 'module' })
        image = await renderImage(worker, source, colors, signal)
        if (signal.aborted) break
        if (cache.size >= 12) cache.delete(cache.keys().next().value)
        cache.set(key, image.cloneNode())
      }
      node.querySelector('img')?.remove()
      node.append(image)
      node.classList.add('diagram-ready')
      node.removeAttribute('title')
      node.classList.remove('rich-error')
      node.removeAttribute('aria-busy')
    } catch {
      worker?.terminate()
      worker = null
      if (!signal.aborted) fail(node, '图表无法排版，已保留原文')
    }
  }
  worker?.terminate()
}

// 仅在实际装不下时显示右侧渐隐并允许键盘横向阅读。字号、行宽及折叠状态均可能变化。
function watchTables(root, signal) {
  const tables = root.querySelectorAll('table')
  if (!tables.length || typeof ResizeObserver === 'undefined') return
  function update(table) {
    const remaining = table.scrollWidth - table.clientWidth
    table.toggleAttribute('data-more-columns', remaining - table.scrollLeft > 1)
    if (remaining > 1) {
      if (table.tabIndex !== 0) table.tabIndex = 0
    } else table.removeAttribute('tabindex')
  }
  const observer = new ResizeObserver(entries => {
    for (const entry of entries) update(entry.target)
  })
  signal.addEventListener('abort', () => observer.disconnect(), { once: true })
  for (const table of tables) {
    observer.observe(table)
    table.addEventListener('scroll', () => update(table), { passive: true, signal })
  }
}

export function enhanceMarkdown(root, signal, cache) {
  if (root.closest('.article-body')) watchTables(root, signal)
  const math = root.querySelectorAll('.folio-math:not(:has(.katex))')
  const charts = root.querySelectorAll('.folio-diagram')
  for (const node of [...math, ...charts]) node.setAttribute('aria-busy', 'true')
  typeset(math, signal)
  diagrams(charts, signal, cache)
}
