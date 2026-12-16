import { getCurrentScope, onScopeDispose } from 'vue'

// 写操作提交守卫：busy 期间重入直接跳过（返回 false），动作结束（含抛错）自动复位。
// 与 useGuardedAsync 不同：提交不像列表加载可“后来者胜”，这里防的是双击重复 POST/PUT。
export async function guardBusy(busyRef, action) {
  if (busyRef.value) return false
  busyRef.value = true
  try {
    await action()
    return true
  } finally {
    busyRef.value = false
  }
}

// 列表/详情加载的竞态守卫：每次 run 自增发号并取消上一次在途请求，
// 只有最新一次调用的结果会交回调用方写状态（乱序 resolve 的旧响应标记 stale 丢弃）。
// 在组件作用域内使用时，卸载自动 abort，避免卸载后继续写 ref。
export function useGuardedAsync() {
  let seq = 0
  let current = null

  // abort 取消当前进行中的请求。
  function abort() {
    seq += 1
    current?.abort()
    current = null
  }

  // run 执行请求并维护加载与错误状态。
  async function run(fn) {
    const call = ++seq
    current?.abort()
    const controller = new AbortController()
    current = controller
    try {
      const value = await fn({ signal: controller.signal })
      if (call !== seq) return { stale: true }
      return { stale: false, value }
    } catch (error) {
      if (call !== seq) return { stale: true, error }
      return { stale: false, error }
    } finally {
      if (call === seq) current = null
    }
  }

  if (getCurrentScope()) onScopeDispose(abort)
  return { run, abort }
}
