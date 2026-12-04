// 时段：按本地小时把一天分成 dawn/day/dusk/night，用于封面底色微调。
// 纯函数，非法 Date 收敛到 day。
export function daypartOf(date = new Date()) {
  const hours = date instanceof Date ? date.getHours() : Number(date)
  if (!Number.isFinite(hours) || hours < 0 || hours > 23) return 'day'
  if (hours >= 5 && hours < 9) return 'dawn'
  if (hours >= 9 && hours < 17) return 'day'
  if (hours >= 17 && hours < 20) return 'dusk'
  return 'night'
}

// 各时段在 4 色 tint 数组上的偏移量：只轮转一位（night 反序），幅度小。
export function tintOffset(daypart) {
  switch (daypart) {
    case 'dawn':
      return 1
    case 'dusk':
      return 2
    case 'night':
      return -1
    default:
      return 0
  }
}
