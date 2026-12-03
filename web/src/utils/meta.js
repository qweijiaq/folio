// 关于页 meta 描述：必须与 server/handlers/seo.go 的 aboutDescription 逐字同口径，
// 否则 SSR 直出（爬虫、禁 JS 首屏）给一句，客户端接管后又换一句，同一 URL 两套描述。
//
// 服务端口径：bio 先按空白压成一行（strings.Join(strings.Fields(bio), " ")），
// 再按 rune 截 120（clipText）；没有 bio 才回落中性文案，主语取站主名，
// 站主名为空再退站名，避免空主语。
const FALLBACK_TEMPLATE = (owner) => `了解 ${owner}：在做的事、擅长领域、精选作品与联系方式。`
const MAX_RUNES = 120

// Go 的 strings.Fields 按 unicode.IsSpace 切词（含 NEL、不换行空格、全角空格），
// 但不认 U+FEFF；JS 的 \s 恰好相反（认 FEFF、不认 NEL）。这里显式列出 IsSpace
// 的字符集，避免两端口径出现「一行压不压得平」的差异。
const SPACE = /[\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+/

// squeezeBio 对齐 Go 的 strings.Fields + Join：多行自述压成一行，词间只留一个
// 半角空格，首尾空白丢弃。meta content 里带换行会被浏览器与抓取器裁掉后半句。
// 不用 trim/split(' ') 之类：JS 与 Go 的「空白」定义不一致，只有按同一字符集切词
// 才能保证两边压出的结果逐字相同（U+FEFF 在 Go 侧不算空白，这里也不当空白）。
export function squeezeBio(bio) {
  if (typeof bio !== 'string') return ''
  return bio.split(SPACE).filter((part) => part !== '').join(' ')
}

// clipRunes 按 Unicode 码点截断。用 Array.from 而不是 .slice(n)：
// 后者按 UTF-16 单元切，会把代理对（emoji、部分扩展汉字）截成半个字符。
export function clipRunes(text, max = MAX_RUNES) {
  const chars = Array.from(String(text ?? ''))
  return chars.length <= max ? chars.join('') : chars.slice(0, max).join('')
}

// aboutDescription 是纯函数：给 owner 对象（{name, bio}）与站名，返回 meta 描述。
// 服务端只关心 bio 与「站主名或站名」两件事，其余字段一概不参与。
export function aboutDescription(owner, siteName) {
  const bio = squeezeBio(owner?.bio)
  if (bio) return clipRunes(bio, MAX_RUNES)
  // 服务端的 siteOwner 已经过 settingText 回落（值空则用配置默认），客户端拿到的
  // owner.name 同样已回落；这里再退一次站名，等价于 Go 侧的空主语兜底。
  const ownerName = String(owner?.name ?? '').trim() || String(siteName ?? '')
  return FALLBACK_TEMPLATE(ownerName)
}
