// 节日彩蛋：按固定公历日期判断（不做农历，避免依赖与误差）。
// festivalOf 返回命中的节日或 null；范围可跨年（如元旦含 12-31 与 01-01）。
export const FESTIVALS = [
  { id: 'new-year', name: '元旦', from: '12-31', to: '01-01', greeting: '新年好，愿新的一年仍有得写。' },
  { id: 'spring', name: '春节前', from: '02-09', to: '02-10', greeting: '快过年了，先把手头的事收一收。' },
  { id: 'christmas', name: '圣诞', from: '12-24', to: '12-25', greeting: ' Merry Christmas，感谢你路过。' }
]

// 把 Date 转 'MM-DD'（本地时区）。
function mdOf(date) {
  const m = String(date.getMonth() + 1).padStart(2, '0')
  const d = String(date.getDate()).padStart(2, '0')
  return `${m}-${d}`
}

// from/to 是否覆盖当天；支持跨年（from > to 视为环绕）。
function inRange(md, from, to) {
  if (from <= to) return md >= from && md <= to
  return md >= from || md <= to
}

export function festivalOf(date = new Date()) {
  if (!(date instanceof Date) || Number.isNaN(date.getTime())) return null
  const md = mdOf(date)
  return FESTIVALS.find((festival) => inRange(md, festival.from, festival.to)) || null
}
