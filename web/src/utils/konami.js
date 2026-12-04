// Konami 序列匹配的纯逻辑：↑↑↓↓←→←→BA。
// 用索引匹配 + 超时重置；输入框/可编辑区内的按键不应走到这里（由调用方判断）。
export const KONAMI_SEQUENCE = [
  'ArrowUp',
  'ArrowUp',
  'ArrowDown',
  'ArrowDown',
  'ArrowLeft',
  'ArrowRight',
  'ArrowLeft',
  'ArrowRight',
  'b',
  'a'
]

// 创建一个可复用的匹配器。返回的 feed(key, now) 在完整命中时返回 true 并自动复位。
// timeout 内没有继续按键就从头开始，避免「上半段」跨很久才被拼完。
export function createKonami({ sequence = KONAMI_SEQUENCE, timeout = 2000 } = {}) {
  let index = 0
  let lastAt = 0
  const matcher = (key, now = Date.now()) => {
    if (index > 0 && now - lastAt > timeout) index = 0
    lastAt = now
    // 大小写不敏感：a/b 与 A/B 都算。
    const normalized = String(key).length === 1 ? String(key).toLowerCase() : key
    if (normalized === sequence[index]) {
      index += 1
      if (index === sequence.length) {
        index = 0
        return true
      }
      return false
    }
    // 失配：若当前键正好是序列第一个，则视为新序列起点，否则清零。
    index = normalized === sequence[0] ? 1 : 0
    return false
  }
  return {
    feed: matcher,
    reset: () => {
      index = 0
      lastAt = 0
    },
    get progress() {
      return index
    }
  }
}
