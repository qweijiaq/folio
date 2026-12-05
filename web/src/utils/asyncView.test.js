import { describe, expect, it, vi } from 'vitest'
import {
  ASYNC_MAX_ATTEMPTS,
  ASYNC_TIMEOUT_MS,
  createAnswerError,
  createAnswerRenderer,
  retryPolicy,
  shouldRetryAsync
} from './asyncView'

// 离线 / 旧 chunk 失效时 import() 会 reject。这里测的是我们自己的策略与状态机：
// 「Vue 在 reject 后渲染 errorComponent」是框架行为，由 e2e 正常路径 + 注释里的推演覆盖。
describe('retryPolicy', () => {
  it('首次失败与第一次自动重试都走 retry', () => {
    const retry = vi.fn()
    const fail = vi.fn()
    retryPolicy(new Error('chunk 404'), retry, fail, 1)
    expect(retry).toHaveBeenCalledTimes(1)
    expect(fail).not.toHaveBeenCalled()
    retryPolicy(new Error('chunk 404'), retry, fail, ASYNC_MAX_ATTEMPTS)
    expect(retry).toHaveBeenCalledTimes(2)
    expect(fail).not.toHaveBeenCalled()
  })

  it('超过次数后 fail，把控制权交回错误态', () => {
    const retry = vi.fn()
    const fail = vi.fn()
    retryPolicy(new Error('chunk 404'), retry, fail, ASYNC_MAX_ATTEMPTS + 1)
    expect(retry).not.toHaveBeenCalled()
    expect(fail).toHaveBeenCalledTimes(1)
  })

  it('shouldRetryAsync 的边界在 max 上，缺省 max 为 2', () => {
    expect(ASYNC_MAX_ATTEMPTS).toBe(2)
    expect(shouldRetryAsync(1)).toBe(true)
    expect(shouldRetryAsync(2)).toBe(true)
    expect(shouldRetryAsync(3)).toBe(false)
    expect(shouldRetryAsync('2')).toBe(true)
  })

  it('timeout 有有限值，避免一直停在加载态', () => {
    expect(ASYNC_TIMEOUT_MS).toBe(15000)
  })
})

describe('createAnswerError', () => {
  it('渲染一行提示 + 重试按钮，点击回调绑到传入的 onRetry', () => {
    const onRetry = vi.fn()
    const Comp = createAnswerError({ onRetry })
    const vnode = Comp.render.call({})

    expect(vnode.props.class).toBe('answer-error')
    const [text, button] = vnode.children
    expect(text.children).toBe('答案加载失败，展开重试')
    expect(button.props.class).toContain('btn')
    expect(button.children).toBe('重试')

    button.props.onClick()
    expect(onRetry).toHaveBeenCalledTimes(1)
  })

  it('带上 name，便于 devtools / 报错定位', () => {
    expect(createAnswerError({ onRetry: () => {} }).name).toBe('AnswerError')
  })
})

// 假 defineAsyncComponent：把配置原样记下来，重试就换一个新定义并重新调 loader。
// 这条链路正是真 Vue 里的行为（定义级 pendingRequest 卡住，必须换定义才发现得了）。
function createHarness(loader) {
  const calls = []
  const define = (opts) => {
    const token = { opts, seq: calls.length }
    calls.push(token)
    return token
  }
  const renderer = createAnswerRenderer({ loader, define })
  return { renderer, calls }
}

describe('createAnswerRenderer', () => {
  it('同一 key 复用定义：模板每次重渲染都 get() 也不该重复建组件', () => {
    const { renderer, calls } = createHarness(() => Promise.resolve({}))
    const a = renderer.get(1)
    expect(renderer.get(1)).toBe(a)
    expect(calls).toHaveLength(1)
    // 不同条目各自一个定义：一条坏答案不能连累整页。
    expect(renderer.get(2)).not.toBe(a)
    expect(calls).toHaveLength(2)
  })

  it('错误态的重试按钮换定义（重新 import），同 key 其它定义不受影响', () => {
    const { renderer, calls } = createHarness(() => Promise.resolve({}))
    const before = renderer.get(7)

    renderer.retry(7)
    const after = renderer.get(7)
    expect(after).not.toBe(before)
    expect(calls).toHaveLength(2)
    expect(calls[1].opts.loader).toBe(calls[0].opts.loader)
  })

  it('retry 后序号递增，旧定义不会被复用', () => {
    const { renderer, calls } = createHarness(() => Promise.resolve({}))
    renderer.get(3)
    renderer.retry(3)
    renderer.get(3)
    renderer.retry(3)
    renderer.get(3)
    expect(calls).toHaveLength(3)
  })

  it('onError：次数内 retry，超了 fail 并标记失败（供折叠再展开自愈）', () => {
    const { renderer, calls } = createHarness(() => Promise.resolve({}))
    renderer.get(9)
    const { onError } = calls[0].opts

    const retry = vi.fn()
    const fail = vi.fn()
    onError(new Error('chunk 404'), retry, fail, 1)
    expect(retry).toHaveBeenCalledTimes(1)
    expect(fail).not.toHaveBeenCalled()
    expect(renderer.hasFailed(9)).toBe(false)

    onError(new Error('chunk 404'), retry, fail, ASYNC_MAX_ATTEMPTS + 1)
    expect(fail).toHaveBeenCalledTimes(1)
    expect(renderer.hasFailed(9)).toBe(true)
  })

  it('折叠再展开只在失败过的条目上换定义，正常条目不重挂', () => {
    const { renderer, calls } = createHarness(() => Promise.resolve({}))
    const ok = renderer.get('ok')
    const badDef = renderer.get('bad')
    const badCall = calls[1]
    badCall.opts.onError(new Error('404'), vi.fn(), vi.fn(), ASYNC_MAX_ATTEMPTS + 1)

    renderer.recoverOnExpand('ok')
    expect(renderer.get('ok')).toBe(ok)

    renderer.recoverOnExpand('bad')
    expect(renderer.get('bad')).not.toBe(badDef)
    expect(renderer.hasFailed('bad')).toBe(false)
  })

  it('recoverOnExpand 对没失败过的 key 是空操作（多次展开只建一个定义）', () => {
    const { renderer, calls } = createHarness(() => Promise.resolve({}))
    renderer.get(5)
    renderer.recoverOnExpand(5)
    renderer.recoverOnExpand(5)
    expect(calls).toHaveLength(1)
  })

  it('每次重试的新定义仍带 errorComponent / timeout / onError', () => {
    const { renderer, calls } = createHarness(() => Promise.resolve({}))
    renderer.get(11)
    renderer.retry(11)
    renderer.get(11)
    for (const { opts } of calls) {
      expect(opts.errorComponent.name).toBe('AnswerError')
      expect(opts.timeout).toBe(ASYNC_TIMEOUT_MS)
      expect(opts.loadingComponent).toBeTruthy()
      expect(typeof opts.onError).toBe('function')
    }
  })
})
