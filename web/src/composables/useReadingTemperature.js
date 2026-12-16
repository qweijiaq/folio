import { computed, onBeforeUnmount, ref } from 'vue'

// 阅读温度计：进度(0–1) + 停留秒数 → 0–4 档，越读越「热」。
// 纯前端、无网络、无持久化；离开页面（卸载）即冷却。
export function temperatureLevel(progress, dwellSeconds) {
  const p = Math.min(1, Math.max(0, Number(progress) || 0))
  const seconds = Math.max(0, Number(dwellSeconds) || 0)
  // 进度打底（0–3），停留满 20 秒加一档，封顶 4。浅读不会热，久读+读深才满档。
  let level = Math.floor(p * 3 + 1e-9)
  if (p >= 0.95) level = 3
  if (seconds >= 20) level = Math.min(4, level + 1)
  return Math.min(4, Math.max(0, level))
}

// useReadingTemperature 跟踪用户阅读活跃度并派生温度状态。
export function useReadingTemperature(progressRef) {
  const dwellSeconds = ref(0)
  let timer = null
  if (typeof window !== 'undefined') {
    timer = window.setInterval(() => {
      dwellSeconds.value += 1
    }, 1000)
  }
  onBeforeUnmount(() => {
    if (timer) window.clearInterval(timer)
    dwellSeconds.value = 0
  })
  // 返回响应式 level：进度或停留时间变化都会驱动 ReadingBar 重渲染。
  const level = computed(() => temperatureLevel(progressRef.value / 100, dwellSeconds.value))
  return { dwellSeconds, level }
}
