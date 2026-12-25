// 搜索接口返回的是截断后的纯文本，表格、旁批和双链可能只剩半段。
export function searchExcerpt(text = '') {
  return String(text || '')
    .replace(/\^\^\[[^\]]*(?:\]|$)/g, '')
    .replace(/\[\[([^\]|]+)(?:\|([^\]]+))?\]\]/g, (_, name, label) => label || name)
    .replace(/\|(?:\s*:?-{3,}:?\s*\|)+/g, ' ')
    .replace(/\s*\|\s+\|\s*/g, '，')
    .replace(/\s+\|\s+/g, ' ')
    .replace(/\s+/g, ' ')
    .trim()
}
