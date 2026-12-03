// 首页模块入场：进入视口一次性加 .is-revealed，之后断开观察不再回收。
//
// 关键约束是「禁 JS / 首帧必须可见」。隐藏态挂在 html.js-ready 之下（见 base.css），
// 这个类只在本 composable 挂载后由 App 加上，所以：
// - Go 直出的 SSR 壳没有 .js-ready，模块默认可见；
// - 禁 JS 访问永远没有 .js-ready，模块也永远可见；
// - 支持 prefers-reduced-motion 的用户，base.css 直接把 .reveal 写成可见。
// 因此本文件只需负责「已经可见的环境里，把还没进视口的模块加动画」。
import { onBeforeUnmount, onMounted } from 'vue'

// js-ready 挂在 <html> 上而不是某个组件容器上：任何页面切换都不重挂，
// 状态只在 App 首次挂载时写一次（App.vue 里调用）。
export function markJsReady() {
  if (typeof document === 'undefined') return
  document.documentElement.classList.add('js-ready')
}

/**
 * @param selector 需要观察的元素选择器，默认 .reveal
 * @param options.rootMargin 预触发距离，默认底部收 10%
 * @param options.once      进入视口后是否停止观察，默认 true（一次性）
 * @returns refresh：内容异步渲染后再扫一遍（首屏数据晚到时不扫，模块会一直停在隐藏态）
 */
export function useReveal(selector = '.reveal', options = {}) {
  const { rootMargin = '0px 0px -10% 0px', once = true } = options
  let observer = null
  const seen = new WeakSet()

  function reveal(el) {
    el.classList.add('is-revealed')
    if (once) observer?.unobserve(el)
  }

  // scan 只负责「登记新增目标」，不再承担 observer 的创建。
  // 观察器与目标解耦的原因：SPA 内回到首页时先渲染的是骨架，挂载瞬间一个 .reveal 都没有，
  // 若在这里因为 targets 为空而提前 return 掉 observer，数据晚到后的 refresh 就永远扫不到东西，
  // 首页下方模块会一直停在 opacity:0。
  function scan() {
    if (typeof document === 'undefined') return
    for (const el of document.querySelectorAll(selector)) {
      // 已经点亮或已在观察的节点跳过：反复 refresh 不应重复登记。
      if (seen.has(el) || el.classList.contains('is-revealed')) continue
      seen.add(el)
      // 不支持 IntersectionObserver 的环境：直接全亮，宁可不做动画也不能把内容锁死。
      if (!observer) {
        reveal(el)
        continue
      }
      // 首屏已进入视野的模块立即点亮：加载一瞬间不应看到「先藏后现」的闪烁。
      const rect = el.getBoundingClientRect()
      if (rect.top < window.innerHeight && rect.bottom > 0) {
        reveal(el)
        continue
      }
      observer.observe(el)
    }
  }

  onMounted(() => {
    // observer 无条件创建，与当前 DOM 里有没有目标无关（见 scan 的注释）。
    if (typeof IntersectionObserver !== 'undefined') {
      observer = new IntersectionObserver(
        (entries) => {
          for (const entry of entries) {
            if (entry.isIntersecting) reveal(entry.target)
          }
        },
        { rootMargin, threshold: 0 }
      )
    }
    scan()
  })

  onBeforeUnmount(() => {
    observer?.disconnect()
    observer = null
  })

  return { refresh: scan }
}
