import { afterEach, describe, expect, it, vi } from 'vitest'
import JSZip from 'jszip'
import { blobFromCanvas, buildExportBlob, buildMarkdown, fetchCoverBlob, sanitizeFilename } from './useArticleExport.js'

describe('sanitizeFilename', () => {
  it('替换非法字符并去首尾点空格', () => {
    expect(sanitizeFilename('a/b:c*d?"e|f')).toBe('a-b-c-d--e-f')
    expect(sanitizeFilename('  .标题. ')).toBe('标题')
  })

  it('空标题回退 untitled', () => {
    expect(sanitizeFilename('')).toBe('untitled')
    expect(sanitizeFilename('   ')).toBe('untitled')
    expect(sanitizeFilename(null)).toBe('untitled')
  })

  it('按 rune 截断到 60 字', () => {
    const long = '字'.repeat(80)
    expect(Array.from(sanitizeFilename(long)).length).toBe(60)
  })
})

describe('buildMarkdown', () => {
  it('带 frontmatter 与一级标题', () => {
    const md = buildMarkdown({ title: '标题"引号', kind: 'article', content: '正文' })
    expect(md).toContain('---')
    expect(md).toContain('# 标题"引号')
    expect(md).toContain('正文')
    expect(md).toContain('\\"引号')
  })

  it('空内容不崩', () => {
    expect(() => buildMarkdown({})).not.toThrow()
  })
})

// 归档里 cover.png 的来源：优先预览画布（与站内所见一致），取不到才回退服务端。
describe('buildExportBlob 封面来源', () => {
  const doc = { id: 12, title: '画布封面', kind: 'article', content: '正文' }

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('预览画布可用时 cover.png 来自 canvas，且不再请求服务端封面', async () => {
    const pngBytes = new Uint8Array([137, 80, 78, 71, 9, 9, 9])
    const fromCanvas = new Blob([pngBytes], { type: 'image/png' })
    const canvas = { toBlob: vi.fn(async (type) => (type === 'image/png' ? fromCanvas : null)) }
    const fetchStub = vi.fn()
    vi.stubGlobal('fetch', fetchStub)

    const blob = await buildExportBlob(doc, { coverSource: canvas })
    expect(canvas.toBlob).toHaveBeenCalledWith('image/png')
    expect(fetchStub).not.toHaveBeenCalled()

    const zip = await JSZip.loadAsync(blob)
    expect(Object.keys(zip.files).sort()).toEqual(['cover.png', '画布封面.md'])
    const coverBytes = await zip.file('cover.png').async('uint8array')
    expect(Array.from(coverBytes)).toEqual(Array.from(pngBytes))
    // 正文仍按 Markdown + frontmatter 打包。
    expect(await zip.file('画布封面.md').async('string')).toContain('# 画布封面')
  })

  it('没有画布（null）时回退服务端封面', async () => {
    const serverPng = new Blob([new Uint8Array([1, 2, 3])], { type: 'image/png' })
    const fetchStub = vi.fn(async () => ({ ok: true, blob: async () => serverPng }))
    vi.stubGlobal('fetch', fetchStub)

    const blob = await buildExportBlob(doc, { coverSource: null })
    expect(fetchStub).toHaveBeenCalledTimes(1)
    expect(String(fetchStub.mock.calls[0][0])).toContain('/api/art/cover.png')

    const zip = await JSZip.loadAsync(blob)
    expect(Array.from(await zip.file('cover.png').async('uint8array'))).toEqual([1, 2, 3])
  })

  it('画布 toBlob 返回 null 时同样回退服务端封面', async () => {
    const canvas = { toBlob: vi.fn(async () => null) }
    const fetchStub = vi.fn(async () => ({ ok: false, blob: async () => null }))
    vi.stubGlobal('fetch', fetchStub)

    const blob = await buildExportBlob(doc, { coverSource: canvas })
    expect(fetchStub).toHaveBeenCalledTimes(1)
    const zip = await JSZip.loadAsync(blob)
    // 服务端也拿不到时只打包 Markdown，不塞空封面。
    expect(Object.keys(zip.files)).toEqual(['画布封面.md'])
  })
})

describe('blobFromCanvas', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('对象没有 toBlob 时返回 null（不抛错）', async () => {
    expect(await blobFromCanvas(null)).toBeNull()
    expect(await blobFromCanvas({})).toBeNull()
  })

  it('toBlob 抛错时返回 null', async () => {
    const canvas = {
      toBlob: () => {
        throw new Error('tainted canvas')
      }
    }
    expect(await blobFromCanvas(canvas)).toBeNull()
  })
})

describe('fetchCoverBlob 降级', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('响应非 2xx 时返回 null', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => ({ ok: false, blob: async () => new Blob([]) })))
    expect(await fetchCoverBlob(1, 'article')).toBeNull()
  })

  it('网络异常时返回 null', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => {
      throw new Error('offline')
    }))
    expect(await fetchCoverBlob(1, 'article')).toBeNull()
  })
})
