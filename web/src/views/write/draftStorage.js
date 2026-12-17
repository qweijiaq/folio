// 只更新当前标签页读过并接管的草稿。其他窗口后来写入的内容不得覆盖或清除。
export function createDraftStorage() {
  const owned = new Map()

  function claim(key, raw) {
    owned.set(key, raw)
  }

  function write(key, raw) {
    const current = localStorage.getItem(key)
    if (current !== raw) {
      if (current !== (owned.get(key) ?? null)) throw new Error('另一窗口已修改草稿')
      localStorage.setItem(key, raw)
    }
    if (localStorage.getItem(key) !== raw) throw new Error('草稿校验失败')
    claim(key, raw)
  }

  function clear(key) {
    try {
      if (owned.has(key) && localStorage.getItem(key) === owned.get(key)) localStorage.removeItem(key)
      owned.delete(key)
    } catch {
      // 不可访问时保留已有备份。
    }
  }

  return { claim, write, clear }
}
