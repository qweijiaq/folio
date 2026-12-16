// parseDate 解析有效日期，空值或非法日期返回 null。
function parseDate(value) {
  if (!value) return null
  const d = new Date(value)
  return Number.isNaN(d.getTime()) ? null : d
}

// shortDateOf 将已解析的日期格式化为简短年月日。
function shortDateOf(d) {
  const m = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  return `${d.getFullYear()}.${m}.${day}`
}

// formatDate 将日期格式化为中文年月日。
export function formatDate(value) {
  const d = parseDate(value)
  return d ? `${d.getFullYear()} 年 ${d.getMonth() + 1} 月 ${d.getDate()} 日` : ''
}

// shortDate 将日期格式化为简短月日。
export function shortDate(value) {
  const d = parseDate(value)
  return d ? shortDateOf(d) : ''
}

// dateTimeShort 将时间格式化为简短日期时间。
export function dateTimeShort(value) {
  const d = parseDate(value)
  if (!d) return ''
  const hh = String(d.getHours()).padStart(2, '0')
  const mm = String(d.getMinutes()).padStart(2, '0')
  return `${shortDateOf(d)} ${hh}:${mm}`
}

// timeAgo 将时间转换为相对时间描述。
export function timeAgo(value) {
  const d = parseDate(value)
  if (!d) return ''
  const diff = Date.now() - d.getTime()
  const minute = 60 * 1000
  const hour = 60 * minute
  const day = 24 * hour
  if (diff < minute) return '刚刚'
  if (diff < hour) return `${Math.floor(diff / minute)} 分钟前`
  if (diff < day) return `${Math.floor(diff / hour)} 小时前`
  if (diff < 30 * day) return `${Math.floor(diff / day)} 天前`
  return shortDateOf(d)
}

// formatNumber 为数字添加千分位分隔。
export function formatNumber(value) {
  const n = Number(value) || 0
  if (n >= 10000) return `${(n / 10000).toFixed(1).replace(/\.0$/, '')}w`
  if (n >= 1000) return `${(n / 1000).toFixed(1).replace(/\.0$/, '')}k`
  return String(n)
}

// readingTime 根据字符数估算阅读时长。
export function readingTime(text) {
  const count = (text || '').trim().length
  return Math.max(1, Math.round(count / 400))
}

// roleLabel 将用户角色转换为中文标签。
export function roleLabel(role) {
  if (role === 'super_admin') return '超级管理员'
  if (role === 'admin') return '管理员'
  return '读者'
}

// formatBytes 将字节数格式化为易读大小。
export function formatBytes(bytes) {
  const value = Number(bytes) || 0
  if (value < 1024) return `${value} B`
  const units = ['KB', 'MB', 'GB']
  let size = value
  let index = -1
  do {
    size /= 1024
    index += 1
  } while (size >= 1024 && index < units.length - 1)
  return `${size >= 10 ? size.toFixed(0) : size.toFixed(1)} ${units[index]}`
}

// formatDuration 把秒数格式化成 m:ss（65 → 1:05），音频/视频卡片与灯箱共用。
export function formatDuration(seconds) {
  const total = Math.max(0, Math.round(Number(seconds) || 0))
  const m = Math.floor(total / 60)
  const s = total % 60
  return `${m}:${String(s).padStart(2, '0')}`
}

// formatCodeGroups 把长数字、账号、邀请码或令牌按每 4 位空格隔开，
// 阅读不易看串行；带短前缀（如 fl_ / folio_）时保留前缀再分组。复制仍用原值。
export function formatCodeGroups(value, size = 4) {
  const raw = String(value ?? '').replace(/\s+/g, '')
  if (!raw) return ''
  const step = Math.max(2, Math.floor(Number(size) || 4))
  const prefixMatch = raw.match(/^([a-zA-Z]{1,8}_)(.+)$/)
  // group 按指定键将列表分组。
  const group = (str) => str.replace(new RegExp(`(.{${step}})(?=.)`, 'g'), '$1 ')
  if (prefixMatch) {
    return `${prefixMatch[1]} ${group(prefixMatch[2])}`
  }
  return group(raw)
}

// truncateMiddle 长文件名/长标识从中间省略，同时保留开头与后缀名，一眼可辨认。
export function truncateMiddle(value, maxLength = 28) {
  const text = String(value ?? '')
  const chars = Array.from(text)
  const limit = Math.max(8, Math.floor(Number(maxLength) || 28))
  if (chars.length <= limit) return text
  const dotIndex = text.lastIndexOf('.')
  const ext = dotIndex > 0 && dotIndex < text.length - 1 ? text.slice(dotIndex) : ''
  const extChars = Array.from(ext)
  if (extChars.length > 0 && extChars.length <= 10 && extChars.length + 5 < limit) {
    const tailKeep = Math.min(4, Math.max(2, Math.floor((limit - extChars.length - 1) * 0.3)))
    const headKeep = Math.max(3, limit - extChars.length - tailKeep - 1)
    const stemChars = Array.from(text.slice(0, dotIndex))
    if (stemChars.length > headKeep + tailKeep) {
      return `${stemChars.slice(0, headKeep).join('')}…${stemChars.slice(-tailKeep).join('')}${ext}`
    }
  }
  const head = Math.ceil((limit - 1) * 0.55)
  const tail = Math.max(2, limit - 1 - head)
  return `${chars.slice(0, head).join('')}…${chars.slice(-tail).join('')}`
}
