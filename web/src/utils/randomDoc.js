// 随机漫游：从已加载列表里随机取一篇。random 可注入，便于单测边界。
export function pickRandomDoc(list, random = defaultRandom) {
  if (!Array.isArray(list) || list.length === 0) return null
  const value = Number(random())
  // random() 约定返回 [0,1)；防御性地把越界值夹回区间。
  const weight = Number.isFinite(value) ? Math.min(0.999999, Math.max(0, value)) : 0
  const index = Math.floor(weight * list.length)
  return list[Math.min(index, list.length - 1)] || null
}

function defaultRandom() {
  if (typeof crypto !== 'undefined' && typeof crypto.getRandomValues === 'function') {
    const buf = new Uint32Array(1)
    crypto.getRandomValues(buf)
    return buf[0] / 0x100000000
  }
  return Math.random()
}
