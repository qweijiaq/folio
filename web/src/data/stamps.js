// 文章里的手绘印章彩蛋：正文写 [[stamp:<id>]]，渲染成可点的印章。
// 最多保留 6 枚；story 未配置的 id 不渲染印章，标记保持原样文本（不吞内容）。
export const STAMPS = {
  'first-commit': {
    label: '第一次提交',
    story: '这个站的第一行代码提交在某个周末下午。那时候它只是两个文件：一个空路由和一句「hello」。',
    icon: 'circle'
  },
  'paper-ink': {
    label: '手绘还原',
    story: '全站没有一张图片封面——封面的纸纹、铅笔线和色块，都是 rough.js 在浏览器里现画的。',
    icon: 'circle'
  },
  'one-person': {
    label: '一个人',
    story: '后端、前端、部署、运维都是同一个人。好处是每个决定都能一以贯之，代价是复杂度必须压到能长期维护。',
    icon: 'circle'
  }
}

// 匹配 [[stamp:id]]；id 允许字母、数字、连字符。
export const STAMP_PATTERN = /\[\[stamp:([a-zA-Z0-9-]{1,40})\]\]/g

// 把文本里的印章标记替换成渲染片段；未知 id 原样保留。返回 { text, stamps }。
// 只替换 html 中匹配到的片段，纯函数，便于在 markdown 渲染后统一处理。
export function applyStamps(html) {
  if (typeof html !== 'string' || !html) return { html: html || '', found: [] }
  const found = []
  const out = html.replace(STAMP_PATTERN, (match, id) => {
    const stamp = STAMPS[id]
    if (!stamp) return match
    if (!found.includes(id)) found.push(id)
    const label = escapeAttr(stamp.label)
    return `<button type="button" class="stamp" data-stamp="${escapeAttr(id)}" aria-label="彩蛋印章：${label}" title="${label}"><span class="stamp-mark"></span><span class="stamp-label">${label}</span></button>`
  })
  return { html: out, found }
}

function escapeAttr(value) {
  return String(value).replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
}
