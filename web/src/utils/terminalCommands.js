// 站点终端（CLI 彩蛋）的命令解析：纯函数、白名单分派，绝不 eval。
// 命令集：help / ls / open / find / cat / clear / theme / whoami
//
// parseCommand 把一行输入解析成 { name, args }，支持双引号内含空格的参数。
// 未知命令返回 { name, args, unknown:true }，由调用方给友好提示。

const KNOWN = new Set(['help', 'ls', 'open', 'find', 'cat', 'clear', 'theme', 'whoami'])

// tokenize 按空格切分，双引号内保留空格（不处理转义，够用即可）。
export function tokenize(input) {
  const text = String(input || '').trim()
  if (!text) return []
  const tokens = []
  let current = ''
  let inQuote = false
  let hasContent = false
  for (const ch of text) {
    if (ch === '"') {
      inQuote = !inQuote
      hasContent = true
      continue
    }
    if (ch === ' ' && !inQuote) {
      if (hasContent) {
        tokens.push(current)
        current = ''
        hasContent = false
      }
      continue
    }
    current += ch
    hasContent = true
  }
  if (hasContent) tokens.push(current)
  return tokens
}

// parseCommand 解析一行命令。
export function parseCommand(input) {
  const tokens = tokenize(input)
  if (!tokens.length) return { name: '', args: [], unknown: false, empty: true }
  const name = tokens[0].toLowerCase()
  return {
    name,
    args: tokens.slice(1),
    unknown: !KNOWN.has(name),
    empty: false
  }
}

export const COMMAND_HELP = [
  ['help', '显示命令列表'],
  ['ls', '列出资源类型'],
  ['open <id|标题>', '打开内容（跳详情）'],
  ['find <关键词>', '按关键词搜索站内内容'],
  ['cat <id>', '查看某条内容的详情'],
  ['clear', '清空终端输出'],
  ['theme <light|dark|terminal|paper>', '切换主题'],
  ['whoami', '显示当前登录身份']
]

export const THEMES = ['light', 'dark', 'terminal', 'paper']
