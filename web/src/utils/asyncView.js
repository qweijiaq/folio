// 按需加载 MarkdownView（188K raw / 75K gz）的失败兜底。
// 离线、或发布新版本后旧 chunk 已被替换时 import() 会 reject；只配 loadingComponent
// 的异步组件在这种情况下留一块空白，折叠再展开也不会重试，只能刷新。
//
// 三条约束决定了这里的写法：
//   ① defineAsyncComponent 的 pendingRequest 是「定义级」的：fail() 之后它停在
//      rejected promise 上，换个 key 重挂同一个定义只会立刻再进错误态，不会再 import。
//      所以每次重试必须给一个全新的定义（键里带尝试序号）。
//   ② 定义级状态还意味着一条答案失败会连累同页其它答案，因此按条目分开建定义。
//   ③ 失败要能「折叠再展开」自愈：用户重新展开时若该条目失败过，就换尝试序号重挂。
import { defineAsyncComponent, h, reactive } from 'vue'

// 15s 还没拿到 chunk：基本是弱网卡死或 chunk 404，交给错误态，别让「正在加载…」一直挂着。
export const ASYNC_TIMEOUT_MS = 15000
// attempts 从 1 开始计数（Vue 传的是「第几次失败」）；attempts≤2 时都重试，
// 即最多重试两次（首次加载 + 2 次重试，共 3 次加载）。
export const ASYNC_MAX_ATTEMPTS = 2

// shouldRetryAsync 判断异步组件失败次数是否仍在重试范围内。
export function shouldRetryAsync(attempts, max = ASYNC_MAX_ATTEMPTS) {
  return Number(attempts) <= max
}

// 直接做 defineAsyncComponent 的 onError：签名 (error, retry, fail, attempts)。
// 次数内 retry()（Vue 会重新调 loader），超了 fail() 交给 errorComponent。
export function retryPolicy(error, retry, fail, attempts, max = ASYNC_MAX_ATTEMPTS) {
  if (shouldRetryAsync(attempts, max)) retry()
  else fail()
}

// 占位：语义是「答案那一行在加载」，不能复用 .resources-loading（整页 64px 空块）。
const AnswerLoading = {
  render: () => h('p', { class: 'answer-loading' }, '正在加载…')
}

// 轻量错误态：一行 muted 文案 + 重试按钮。内联 render 而不是 SFC，是为了它和视图
// 同属一个 chunk——断网时这个错误态本身必须能画出来，不能再去拉文件。
export function createAnswerError({ onRetry }) {
  return {
    name: 'AnswerError',
    props: { error: { default: null } },
    // render 渲染加载失败提示与重试按钮。
    render() {
      return h('div', { class: 'answer-error' }, [
        h('p', { class: 'answer-error-text' }, '答案加载失败，展开重试'),
        h('button', { type: 'button', class: 'btn btn-sm', onClick: onRetry }, '重试')
      ])
    }
  }
}

// 每条答案一个「槽」：按 key 取异步组件定义，重试 = 换尝试序号 = 换新定义（重新 import）。
// define 只作测试注入用（默认就是 defineAsyncComponent），生产路径不传。
export function createAnswerRenderer({ loader, define = defineAsyncComponent }) {
  // reactive Map：模板里 answers.get(key) 读到尝试序号，序号一变就重渲染、换掉组件。
  const attempts = reactive(new Map())
  const failed = new Set()
  const defs = new Map()

  // bump 递增条目的尝试序号并清空失败标记。
  function bump(key) {
    failed.delete(key)
    attempts.set(key, (attempts.get(key) || 0) + 1)
  }

  // get 按条目和尝试序号返回异步组件定义。
  function get(key) {
    const seq = attempts.get(key) || 0
    const id = `${key}#${seq}`
    const cached = defs.get(id)
    if (cached) return cached
    const def = define({
      loader,
      loadingComponent: AnswerLoading,
      errorComponent: createAnswerError({ onRetry: () => bump(key) }),
      delay: 120,
      timeout: ASYNC_TIMEOUT_MS,
      onError: (error, retry, fail, n) => {
        if (!shouldRetryAsync(n)) failed.add(key)
        retryPolicy(error, retry, fail, n)
      }
    })
    defs.set(id, def)
    return def
  }

  // 折叠再展开时调用：只有失败过的条目才换新定义，正常条目不重挂（答案留在页面上）。
  function recoverOnExpand(key) {
    if (failed.has(key)) bump(key)
  }

  return { get, retry: bump, recoverOnExpand, hasFailed: (key) => failed.has(key) }
}
