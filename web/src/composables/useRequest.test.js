import { describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { guardBusy, useGuardedAsync } from './useRequest.js'

describe('useGuardedAsync', () => {
  it('乱序 resolve 时只有最新一次的结果有效', async () => {
    const { run } = useGuardedAsync()
    let resolveSlow
    const slow = run(
      () =>
        new Promise((resolve) => {
          resolveSlow = resolve
        })
    )
    const fast = run(async () => 'fast')
    expect(await fast).toEqual({ stale: false, value: 'fast' })
    resolveSlow('slow')
    const slowResult = await slow
    expect(slowResult.stale).toBe(true)
    expect(slowResult.value).toBeUndefined()
  })

  it('后一次 run 会 abort 前一次的 signal，其错误按 stale 丢弃', async () => {
    const { run } = useGuardedAsync()
    const first = run(
      ({ signal }) =>
        new Promise((_, reject) => {
          signal.addEventListener('abort', () => reject(new Error('canceled')), { once: true })
        })
    )
    const second = run(async () => 'second')
    expect(await second).toEqual({ stale: false, value: 'second' })
    const firstResult = await first
    expect(firstResult.stale).toBe(true)
  })

  it('最新一次的错误原样交回调用方处理', async () => {
    const { run } = useGuardedAsync()
    const boom = new Error('boom')
    const result = await run(async () => {
      throw boom
    })
    expect(result.stale).toBe(false)
    expect(result.error).toBe(boom)
  })

  it('abort() 之后旧的 pending 结果失效', async () => {
    const { run, abort } = useGuardedAsync()
    let resolveFirst
    const first = run(
      () =>
        new Promise((resolve) => {
          resolveFirst = resolve
        })
    )
    abort()
    resolveFirst('late')
    expect((await first).stale).toBe(true)
  })
})

describe('guardBusy', () => {
  it('busy 期间重入直接跳过，动作只执行一次', async () => {
    const busy = ref(false)
    let release
    const action = vi.fn(
      () =>
        new Promise((resolve) => {
          release = resolve
        })
    )
    const first = guardBusy(busy, action)
    expect(busy.value).toBe(true)
    const second = await guardBusy(busy, action)
    expect(second).toBe(false)
    release()
    expect(await first).toBe(true)
    expect(action).toHaveBeenCalledTimes(1)
    expect(busy.value).toBe(false)
  })

  it('动作成功后复位标志并返回 true', async () => {
    const busy = ref(false)
    const ok = await guardBusy(busy, async () => 'done')
    expect(ok).toBe(true)
    expect(busy.value).toBe(false)
  })

  it('动作抛错也会复位标志，错误原样上抛', async () => {
    const busy = ref(false)
    const boom = new Error('boom')
    await expect(
      guardBusy(busy, async () => {
        throw boom
      })
    ).rejects.toBe(boom)
    expect(busy.value).toBe(false)
  })
})
