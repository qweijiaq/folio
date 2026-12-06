// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import AiFeedbackPanel from './AiFeedbackPanel.vue'

// 后台面板的汇总/筛选/展开都在模板分支里，只能真正挂载后再断言 DOM。
// 其余前端测试仍是 node 环境；这里按文件切到 jsdom，避免给全套测试换环境。
const SUMMARY = {
  total: 2,
  helpful: 1,
  unhelpful: 1,
  helpfulRate: 0.5,
  byProvider: [
    { provider: 'deepseek', total: 1, helpful: 1, unhelpful: 0 },
    { provider: 'openai', total: 1, helpful: 0, unhelpful: 1 }
  ]
}

const ITEMS = [
  {
    id: 1,
    userID: 7,
    username: 'jia',
    nickname: '佳',
    provider: 'deepseek',
    model: 'deepseek-chat',
    question: '怎么发布文章？',
    answer: '在写作页点发布即可。',
    questionExcerpt: '怎么发布文章？',
    answerExcerpt: '在写作页点发布即可。',
    helpful: true,
    createdAt: '2026-12-06T10:00:00Z'
  },
  {
    id: 2,
    userID: 8,
    username: 'qwe',
    nickname: 'q',
    provider: 'openai',
    model: 'gpt-5',
    question: '为什么私有文档搜不到？',
    answer: '私有文档不进检索语料。',
    questionExcerpt: '为什么私有文档搜不到？',
    answerExcerpt: '私有文档不进检索语料。',
    helpful: false,
    createdAt: '2026-12-06T11:00:00Z'
  }
]

function jsonResponse(payload) {
  return {
    ok: true,
    status: 200,
    headers: { get: () => 'application/json' },
    json: async () => payload
  }
}

// 等 onMounted 里的 await 链跑完（fetch → 写 ref → 重渲染）。
async function flush() {
  for (let i = 0; i < 5; i += 1) {
    await nextTick()
    await Promise.resolve()
  }
}

function mountPanel() {
  const host = document.createElement('div')
  document.body.appendChild(host)
  const app = createApp(AiFeedbackPanel)
  app.mount(host)
  return { host, app }
}

let calls

beforeEach(() => {
  calls = []
  document.body.innerHTML = ''
})

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('AiFeedbackPanel', () => {
  it('渲染有用率与按 provider 分组，列表默认显示摘要', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url) => {
        calls.push(String(url))
        return jsonResponse({ items: ITEMS, total: 2, page: 1, pageSize: 10, summary: SUMMARY })
      })
    )

    const { host, app } = mountPanel()
    await flush()

    expect(calls.length).toBe(1)
    expect(calls[0]).toContain('/api/admin/ai-feedback')
    expect(calls[0]).toContain('page=1')
    // 默认不带 helpful 参数（全部）。
    expect(calls[0]).not.toContain('helpful=')

    const text = host.textContent
    expect(host.querySelector('[data-testid="helpful-rate"]').textContent.trim()).toBe('50.0%')
    expect(host.querySelector('[data-testid="total-count"]').textContent.trim()).toBe('2')
    expect(host.querySelector('[data-testid="split-count"]').textContent).toContain('1')
    expect(text).toContain('deepseek')
    expect(text).toContain('openai')
    expect(text).toContain('@jia')
    expect(text).toContain('怎么发布文章？')
    // 折叠态不渲染答案全文。
    expect(text).not.toContain('在写作页点发布即可。')

    app.unmount()
  })

  it('点「只看无用」带 helpful=false 重新请求，点开条目展开完整问答', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url) => {
        calls.push(String(url))
        const onlyUnhelpful = String(url).includes('helpful=false')
        return jsonResponse({
          items: onlyUnhelpful ? [ITEMS[1]] : ITEMS,
          total: onlyUnhelpful ? 1 : 2,
          page: 1,
          pageSize: 10,
          summary: SUMMARY
        })
      })
    )

    const { host, app } = mountPanel()
    await flush()

    const filterButton = Array.from(host.querySelectorAll('button')).find((btn) =>
      btn.textContent.includes('只看无用')
    )
    expect(filterButton).toBeTruthy()
    filterButton.click()
    await flush()

    expect(calls.length).toBe(2)
    expect(calls[1]).toContain('helpful=false')
    expect(host.textContent).toContain('为什么私有文档搜不到？')
    expect(host.textContent).not.toContain('怎么发布文章？')

    const expandButton = Array.from(host.querySelectorAll('button')).find((btn) =>
      btn.textContent.includes('展开全文')
    )
    expect(expandButton).toBeTruthy()
    expandButton.click()
    await flush()

    expect(host.textContent).toContain('私有文档不进检索语料。')
    expect(
      Array.from(host.querySelectorAll('button')).some((btn) => btn.textContent.includes('收起'))
    ).toBe(true)

    app.unmount()
  })

  it('没有反馈时给空状态，不渲染空列表', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        jsonResponse({ items: [], total: 0, page: 1, pageSize: 10, summary: { ...SUMMARY, total: 0, helpful: 0, unhelpful: 0, helpfulRate: 0, byProvider: [] } })
      )
    )

    const { host, app } = mountPanel()
    await flush()

    expect(host.textContent).toContain('还没有反馈')
    expect(host.querySelector('.ai-feedback-item')).toBeNull()
    // 空数据时有用率显示占位，而不是误导性的 0.0%。
    expect(host.querySelector('[data-testid="helpful-rate"]').textContent.trim()).toBe('—')

    app.unmount()
  })
})
