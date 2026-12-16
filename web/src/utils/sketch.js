import { SANS_FONT_STACK } from './fonts'

// 封面的画布尺寸只跟「CSS 宽 × DPR（封顶 2）」走：
// 以前固定 1200×600 在 352px 卡上是 3.4 倍过采样，纯属喂给显存的垃圾。
export function computeCoverSize(cssWidth, dpr = 2) {
  const css = Number(cssWidth)
  const ratio = Number(dpr)
  // 量不到宽度（display:none / 尚未布局）时退回 600×300 的小画布：
  // 等真进入视口、拿到宽度后还会重绘，不该先按满尺寸烧一块显存。
  if (!Number.isFinite(css) || css <= 0) return { w: 600, h: 300 }
  const scale = Number.isFinite(ratio) && ratio > 0 ? Math.min(ratio, 2) : 1
  const w = Math.min(1200, Math.round(css * scale))
  return { w, h: Math.round(w / 2) }
}

// hashSeed 计算字符串的 FNV-1a 哈希种子。
export function hashSeed(value) {
  const text = String(value ?? 'folio')
  let h = 2166136261
  for (let i = 0; i < text.length; i += 1) {
    h ^= text.charCodeAt(i)
    h = Math.imul(h, 16777619)
  }
  return h >>> 0
}

// cssColors 从元素样式中读取封面绘制使用的设计色。
function cssColors(el) {
  const style = getComputedStyle(el)
  // read 读取单个 CSS 变量，缺失时使用回退色。
  const read = (name, fallback) => (style.getPropertyValue(name) || '').trim() || fallback
  return {
    paper: read('--paper', '#f4f3ee'),
    surface: read('--surface', '#fbfaf6'),
    ink: read('--ink', '#1d1d1a'),
    inkSoft: read('--ink-soft', '#57564f'),
    accent: read('--accent', '#2f4f9e'),
    accentSoft: read('--accent-soft', '#e2e7f5'),
    line: read('--line', '#d9d6cb'),
    tints: [1, 2, 3, 4].map((i) => read(`--tint-${i}`, '#efeee7'))
  }
}

// firstGlyph 取标题首字形作为封面主字。
function firstGlyph(value) {
  const chars = Array.from(String(value || '').trim())
  if (!chars.length) return '·'
  const char = chars[0]
  return /[a-z]/.test(char) ? char.toUpperCase() : char
}

// displayScale 计算画布像素与实际显示尺寸的比例。
function displayScale(canvas) {
  const width = canvas.getBoundingClientRect().width || canvas.clientWidth || canvas.width
  return canvas.width / Math.max(width, 1)
}

// clamp 将数值限制在最小与最大值之间。
function clamp(value, min, max) {
  return Math.min(max, Math.max(min, value))
}

// seededRandom 创建可复现的伪随机数生成器。
function seededRandom(seed) {
  let state = (seed >>> 0) || 0x9e3779b9
  return () => {
    state ^= state << 13
    state >>>= 0
    state ^= state >>> 17
    state ^= state << 5
    state >>>= 0
    return state / 4294967296
  }
}

// drawGrain 在封面上绘制纸纹颗粒与发丝线。
function drawGrain(ctx, width, height, colors, random) {
  ctx.save()
  for (let i = 0; i < 34; i += 1) {
    const x = random() * width
    const y = random() * height
    const dot = 0.7 + random() * 1.5
    ctx.globalAlpha = 0.05 + random() * 0.07
    ctx.fillStyle = colors.ink
    ctx.beginPath()
    ctx.arc(x, y, dot, 0, Math.PI * 2)
    ctx.fill()
  }
  ctx.globalAlpha = 0.09
  ctx.strokeStyle = colors.ink
  // 发丝线跟着画布宽走：352px 卡上 1px 画布线缩放后只剩 0.3px，等于没画。
  ctx.lineWidth = Math.max(1, width / 900)
  for (let i = 0; i < 12; i += 1) {
    const x = 40 + random() * (width - 80)
    const y = 30 + random() * (height - 60)
    const length = 8 + random() * 22
    ctx.beginPath()
    ctx.moveTo(x, y)
    ctx.lineTo(x + length, y + (random() - 0.5) * 3)
    ctx.stroke()
  }
  ctx.restore()
}

// cleanCoverText 清理 Markdown 标记，提取封面可用的纯文本。
function cleanCoverText(value) {
  return String(value ?? '')
    .replace(/!\[[^\]]*\]\([^)]*\)/g, ' ')
    .replace(/!\[[^\]]*\]\[[^\]]*\]/g, ' ')
    .replace(/^\[[^\]]+\]:.*$/gm, ' ')
    .replace(/\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/\[([^\]]*)\]\[[^\]]*\]/g, '$1')
    .replace(/https?:\/\/\S+/g, ' ')
    .replace(/[`*_>#~]/g, ' ')
    .replace(/\s+/g, ' ')
    .trim()
}

// ellipsizeLines 将文本按最大宽度截断并添加省略号。
function ellipsizeLines(measure, lines, maxWidth) {
  const last = lines[lines.length - 1] || ''
  const chars = Array.from(last)
  while (chars.length && measure(chars.join('') + '…') > maxWidth) chars.pop()
  lines[lines.length - 1] = chars.join('') + '…'
  return lines
}

// 折行只依赖「量宽」这一个能力（ctx.measureText），所以能被纯函数测试覆盖：
// 传入 { measureText } 即可，不必真开一张 canvas。
export function wrapCoverText(ctx, text, maxWidth, maxLines = 2) {
  // measure 测量文本在指定字体下的宽度。
  const measure = (value) => ctx.measureText(value).width
  const chars = Array.from(String(text ?? '').trim())
  const lines = []
  let line = ''
  for (let i = 0; i < chars.length; i += 1) {
    const test = line + chars[i]
    if (line && measure(test) > maxWidth) {
      lines.push(line)
      line = chars[i]
      if (lines.length === maxLines) return ellipsizeLines(measure, lines, maxWidth)
    } else {
      line = test
    }
  }
  if (line) lines.push(line)
  if (lines.length > maxLines) {
    lines.length = maxLines
    return ellipsizeLines(measure, lines, maxWidth)
  }
  return lines
}

// truncateCanvasText 在画布上逐行截断并绘制文本。
function truncateCanvasText(ctx, text, maxWidth) {
  if (ctx.measureText(text).width <= maxWidth) return text
  const chars = Array.from(text)
  while (chars.length && ctx.measureText(chars.join('') + '…').width > maxWidth) chars.pop()
  return chars.join('') + '…'
}

// tailLines 取前 maxLines 行，被裁掉时给末行补省略号。
function tailLines(ctx, lines, maxLines, maxWidth) {
  const shown = lines.slice(0, maxLines)
  if (shown.length && shown.length < lines.length) {
    const last = shown.length - 1
    shown[last] = truncateCanvasText(ctx, shown[last] + '…', maxWidth)
  }
  return shown
}

// 封面/头像用规整无衬线，与去掉手绘后的全站调性保持一致。
const coverHandFont = SANS_FONT_STACK

// 行高/间距常量：绘制与版面计算共用一份，测试里也按同一套校准。
export const COVER_TITLE_LINE_RATIO = 1.2
export const COVER_ABSTRACT_LINE_RATIO = 1.42
// 摘要首行基线到标题末行基线的空隙（abstractSize 倍数）。
const COVER_ABSTRACT_GAP_RATIO = 1.6
// 标签文字底到标签基线的距离（tagSize 倍数）——尺就画在这条基线上。
export const COVER_TAG_GAP_RATIO = 1.5
// 西文降部余量（字号倍数）：判「最后一行底」时按基线再加这么多。
export const COVER_DESCENT_RATIO = 0.22

// 版面纯函数：封面所有纵向基线只在这里算一次。
// 早先摘要起点只跟 cardH*0.54 取 max，窄画布上「标题 2 行 + 摘要 2 行」会压住标签
// 甚至越出画布（DPR1 的 367×184、doc-card--row 的 260×130 都实测过）。
// 字号下限按「CSS px」给，再由 scale 折回画布单位：DPR2 的 352 卡上摘要仍是 22 画布单位
// （11 CSS px），而同一张卡 DPR1 时不会顶着 22 个画布单位把 130px 高的卡撑爆。
// 布局互斥顺序：标题减行 → 摘要缩到标签尺上方 → 仍放不下就减摘要行 → 一行都没有就不画摘要。
export function computeCoverLayout(width, height, {
  titleLines = 2,
  abstractLines = 2,
  scale = 1
} = {}) {
  const w = Number(width) || 0
  const h = Number(height) || 0
  const ratio = Number(scale) > 0 ? Number(scale) : 1

  const cardX = Math.round(w * 0.075)
  const cardY = Math.round(h * 0.093)
  const cardW = w - cardX * 2
  const cardH = h - cardY * 2
  const padX = Math.round(w * 0.042)

  const titleSize = clamp(Math.round(w * 0.062), Math.round(16 * ratio), 72)
  const abstractSize = Math.max(Math.round(11 * ratio), Math.round(w * 0.026))
  const tagSize = Math.max(Math.round(10 * ratio), Math.round(w * 0.022))
  const eyebrowSize = Math.max(Math.round(10 * ratio), Math.round(w * 0.02))

  const titleLineHeight = Math.round(titleSize * COVER_TITLE_LINE_RATIO)
  const abstractLineHeight = Math.round(abstractSize * COVER_ABSTRACT_LINE_RATIO)
  const titleStart = cardY + Math.round(cardH * 0.37)
  const tagBaseline = cardY + cardH - Math.round(cardH * 0.065)
  const tagTop = tagBaseline - Math.round(tagSize * COVER_TAG_GAP_RATIO)
  const descent = abstractSize * COVER_DESCENT_RATIO

  // 标题先让位：窄画布上两行标题自己就可能压到标签尺。
  let fitTitleLines = clamp(Math.round(Number(titleLines) || 0) || 1, 1, 2)
  while (
    fitTitleLines > 1 &&
    titleStart + (fitTitleLines - 1) * titleLineHeight + Math.round(titleSize * COVER_DESCENT_RATIO) > tagTop
  ) {
    fitTitleLines -= 1
  }
  const lastTitleBaseline = titleStart + (fitTitleLines - 1) * titleLineHeight

  // 摘要的自然起点：标题末行之下留一口气，或卡高 54% 处，取更靠下的那个。
  const minStart = lastTitleBaseline + Math.round(abstractSize * COVER_ABSTRACT_GAP_RATIO)
  const naturalStart = Math.max(minStart, cardY + Math.round(cardH * 0.54))
  const wanted = clamp(Math.round(Number(abstractLines) || 0), 0, 2)
  let fitAbstractLines = 0
  let abstractStart = null
  // 行数从多往少试：每档先把整块压在标签尺上方，压不到标题下沿之上就减一行。
  for (let lines = wanted; lines > 0; lines -= 1) {
    const room = tagTop - (lines - 1) * abstractLineHeight - descent
    const start = Math.max(minStart, Math.min(naturalStart, room))
    if (start + (lines - 1) * abstractLineHeight + descent <= tagTop) {
      abstractStart = Math.round(start)
      fitAbstractLines = lines
      break
    }
  }

  return {
    width: w,
    height: h,
    scale: ratio,
    cardX,
    cardY,
    cardW,
    cardH,
    padX,
    textX: cardX + padX,
    textW: cardW - padX * 2,
    accentBarY: cardY + Math.round(cardH * 0.09),
    accentBarW: Math.round(w * 0.037),
    eyebrowSize,
    eyebrowBaseline: cardY + Math.round(cardH * 0.185),
    titleSize,
    titleStart,
    titleLineHeight,
    titleLines: fitTitleLines,
    abstractSize,
    abstractStart,
    abstractLineHeight,
    abstractLines: fitAbstractLines,
    tagSize,
    tagBaseline,
    tagTop
  }
}

// roundRectPath 在画布上创建圆角矩形路径。
function roundRectPath(ctx, x, y, w, h, radius) {
  const r = Math.max(0, Math.min(radius, w / 2, h / 2))
  ctx.beginPath()
  ctx.moveTo(x + r, y)
  ctx.arcTo(x + w, y, x + w, y + h, r)
  ctx.arcTo(x + w, y + h, x, y + h, r)
  ctx.arcTo(x, y + h, x, y, r)
  ctx.arcTo(x, y, x + w, y, r)
  ctx.closePath()
}

// 封面：一张安静的索引卡。默认带标题/摘要/标签；卡片下方已经重复这些文字的
// 场景（列表卡）传 textless，只留图案——与禁 JS 时服务端直出的 cover.svg 同语言。
export function drawCover(canvas, {
  seed = 'folio',
  kind = 'article',
  label = '',
  abstract = '',
  tags = [],
  category = '',
  textless = false
} = {}) {
  if (!canvas) return
  const ctx = canvas.getContext('2d')
  const width = canvas.width
  const height = canvas.height
  const colors = cssColors(canvas)
  const h = hashSeed(`${seed}|${kind}`)
  const scale = displayScale(canvas)
  const random = seededRandom(h ^ 0x9e3779b9)

  ctx.clearRect(0, 0, width, height)
  const tintIndex = h % colors.tints.length
  ctx.fillStyle = colors.tints[tintIndex]
  ctx.fillRect(0, 0, width, height)
  drawGrain(ctx, width, height, colors, random)

  if (kind === 'user') {
    ctx.save()
    ctx.strokeStyle = colors.line
    ctx.globalAlpha = 0.55
    ctx.lineWidth = Math.max(1, 1.2 * scale)
    ctx.beginPath()
    ctx.arc(width * 0.8, height * 0.52, height * 0.3, 0, Math.PI * 2)
    ctx.stroke()
    ctx.globalAlpha = 1
    ctx.fillStyle = colors.accent
    ctx.fillRect(width * 0.08, height * 0.5, 46, Math.max(2, 1.6 * scale))
    ctx.restore()
    return
  }

  if (textless) {
    // 纯图案封面：一叠微微错开的索引卡 + 一笔强调色。列表卡下方已经写着
    // 标题/摘要/标签，这里再画一遍就是重复；只留「资料卡」的视觉隐喻。
    // 用 seed 决定叠放方向与偏移，避免整站卡片长得一模一样。
    ctx.save()
    const layers = 3
    const tilt = ((h % 5) - 2) * 0.006
    const lift = height * (0.03 + (h % 3) * 0.008)
    const baseX = width * 0.12
    const baseY = height * 0.22
    const baseW = width * 0.76
    const baseH = height * 0.56
    for (let i = layers - 1; i >= 0; i -= 1) {
      const x = baseX + i * width * 0.018
      const y = baseY - i * lift
      const w = baseW - i * width * 0.02
      const r = Math.round(width * 0.012)
      ctx.save()
      ctx.translate(x + w / 2, y + baseH / 2)
      ctx.rotate(tilt * (i + 1))
      ctx.translate(-(x + w / 2), -(y + baseH / 2))
      ctx.globalAlpha = i === 0 ? 1 : 0.55 - i * 0.12
      ctx.fillStyle = colors.surface
      roundRectPath(ctx, x, y, w, baseH, r)
      ctx.fill()
      ctx.globalAlpha = i === 0 ? 0.9 : 0.5
      ctx.strokeStyle = colors.line
      ctx.lineWidth = Math.max(1, 1.2 * scale)
      roundRectPath(ctx, x, y, w, baseH, r)
      ctx.stroke()
      ctx.restore()
    }
    // 最上层卡片的「书脊」：一笔强调色 + 一根细线，暗示这是一份有内容的资料。
    ctx.fillStyle = colors.accent
    ctx.fillRect(baseX + baseW * 0.08, baseY + baseH * 0.2, Math.max(30, width * (0.05 + (h % 4) * 0.012)), Math.max(2.5, 2 * scale))
    ctx.globalAlpha = 0.5
    ctx.strokeStyle = colors.line
    ctx.lineWidth = Math.max(1, scale)
    ctx.beginPath()
    ctx.moveTo(baseX + baseW * 0.08, baseY + baseH * 0.46)
    ctx.lineTo(baseX + baseW * (0.34 + (h % 6) * 0.06), baseY + baseH * 0.46)
    ctx.stroke()
    ctx.restore()
    return
  }

  const titleText = cleanCoverText(label)
  const displayTitle = titleText || (kind === 'doc' ? '未命名文档' : '未命名文章')
  const abstractText = cleanCoverText(abstract)
  const tagList = (Array.isArray(tags) ? tags : [])
    .map(cleanCoverText)
    .filter(Boolean)
    .slice(0, 4)
  const categoryText = cleanCoverText(category)
  const typeLabel = kind === 'doc' ? '文档' : '文章'
  const eyebrow = categoryText ? `${categoryText} · ${typeLabel}` : typeLabel

  // 先折行拿到实际行数，再据此算版面（窄画布上会被减行）；版面公式只在
  // computeCoverLayout 里出现一次，绘制不再自己重复一套比例。
  const probe = computeCoverLayout(width, height, { scale })
  ctx.font = `600 ${probe.titleSize}px ${coverHandFont}`
  const titleLines = wrapCoverText(ctx, displayTitle, probe.textW, 2)
  ctx.font = `${probe.abstractSize}px ${coverHandFont}`
  const abstractLines = abstractText ? wrapCoverText(ctx, abstractText, probe.textW, 2) : []

  const layout = computeCoverLayout(width, height, {
    scale,
    titleLines: titleLines.length,
    abstractLines: abstractLines.length
  })
  const {
    cardX,
    cardY,
    cardW,
    cardH,
    textX,
    textW,
    eyebrowSize,
    eyebrowBaseline,
    accentBarY,
    accentBarW,
    titleSize,
    titleStart,
    titleLineHeight,
    abstractSize,
    abstractStart,
    abstractLineHeight,
    tagSize,
    tagBaseline,
    tagTop
  } = layout

  // 卡片底与描边共用同一条圆角路径，少一次路径构建与状态切换。
  ctx.save()
  const cardRadius = Math.round(width * 0.015)
  roundRectPath(ctx, cardX, cardY, cardW, cardH, cardRadius)
  ctx.globalAlpha = 0.86
  ctx.fillStyle = colors.surface
  ctx.fill()
  ctx.globalAlpha = 1
  ctx.strokeStyle = colors.line
  ctx.lineWidth = Math.max(1, 1.2 * scale)
  ctx.stroke()
  ctx.restore()

  ctx.textAlign = 'left'
  ctx.textBaseline = 'alphabetic'

  ctx.fillStyle = colors.accent
  ctx.fillRect(textX, accentBarY, accentBarW, Math.max(2, 1.6 * scale))

  ctx.font = `500 ${eyebrowSize}px ${coverHandFont}`
  ctx.fillStyle = colors.inkSoft
  ctx.fillText(truncateCanvasText(ctx, eyebrow, textW), textX, eyebrowBaseline)

  // 窄画布上标题被减行时补省略号，别让半句话悬在那里。
  ctx.font = `600 ${titleSize}px ${coverHandFont}`
  ctx.fillStyle = colors.ink
  const shownTitleLines = tailLines(ctx, titleLines, layout.titleLines, textW)
  shownTitleLines.forEach((line, index) => {
    ctx.fillText(line, textX, titleStart + index * titleLineHeight)
  })

  if (abstractText && abstractStart !== null) {
    ctx.font = `${abstractSize}px ${coverHandFont}`
    ctx.fillStyle = colors.inkSoft
    ctx.globalAlpha = 0.88
    // 摘要最多两行：卡面上三行小字就成灰雾了，宁可截；极窄画布上再减到 1 行或 0 行。
    const shownAbstractLines = tailLines(ctx, abstractLines, layout.abstractLines, textW)
    shownAbstractLines.forEach((line, index) => {
      ctx.fillText(line, textX, abstractStart + index * abstractLineHeight)
    })
    ctx.globalAlpha = 1
  }

  if (tagList.length) {
    // 唯一一条平直基线：手绘框里留一根尺，反而更像真的索引卡。
    ctx.save()
    ctx.globalAlpha = 0.36
    ctx.strokeStyle = colors.line
    ctx.lineWidth = Math.max(1, scale)
    ctx.beginPath()
    ctx.moveTo(textX, tagTop)
    ctx.lineTo(textX + textW, tagTop)
    ctx.stroke()
    ctx.restore()

    ctx.font = `${tagSize}px ${coverHandFont}`
    ctx.fillStyle = colors.inkSoft
    const tagLine = tagList.map((tag) => `#${tag}`).join('  ·  ')
    ctx.fillText(truncateCanvasText(ctx, tagLine, textW), textX, tagBaseline)
  }
}

// 极简头像：一个手绘圆 + 一个字。
export function drawAvatar(canvas, { seed = 'folio', label = '' } = {}) {
  if (!canvas) return
  const ctx = canvas.getContext('2d')
  const size = canvas.width
  const colors = cssColors(canvas)
  const h = hashSeed(seed || label || 'folio')

  ctx.clearRect(0, 0, size, size)
  // 规整头像：整块柔和底色 + 第一字母，无手绘圆环。
  ctx.fillStyle = colors.tints[h % colors.tints.length]
  ctx.fillRect(0, 0, size, size)

  ctx.fillStyle = h % 4 === 0 ? colors.accent : colors.ink
  ctx.font = `500 ${Math.round(size * 0.44)}px ${coverHandFont}`
  ctx.textAlign = 'center'
  ctx.textBaseline = 'middle'
  ctx.fillText(firstGlyph(label || seed), size / 2, size * 0.53)
}

// svgPath 将点列转换为 SVG 路径字符串。
function svgPath(svg, d, { stroke, strokeWidth = 2, fill = 'none' } = {}) {
  const path = document.createElementNS('http://www.w3.org/2000/svg', 'path')
  path.setAttribute('d', d)
  path.setAttribute('fill', fill)
  path.setAttribute('stroke', stroke)
  path.setAttribute('stroke-width', String(strokeWidth))
  path.setAttribute('stroke-linecap', 'round')
  path.setAttribute('stroke-linejoin', 'round')
  return path
}

// 标题下的强调线：改为规整的平滑下划线（不再用手绘抖动），
// 与全站「干净、克制」的调性一致。circle/squiggle/arrow 也换成几何版本。
export function drawAccent(svg, variant = 'underline', tone = 'accent') {
  if (!svg) return
  svg.innerHTML = ''
  const colors = cssColors(svg)
  const stroke = tone === 'ink' ? colors.ink : colors.accent

  if (variant === 'circle') {
    const ellipse = document.createElementNS('http://www.w3.org/2000/svg', 'ellipse')
    ellipse.setAttribute('cx', '100')
    ellipse.setAttribute('cy', '40')
    ellipse.setAttribute('rx', '84')
    ellipse.setAttribute('ry', '30')
    ellipse.setAttribute('fill', 'none')
    ellipse.setAttribute('stroke', stroke)
    ellipse.setAttribute('stroke-width', '2')
    svg.appendChild(ellipse)
    return
  }
  if (variant === 'squiggle') {
    // 平滑波浪：一条干净的起伏曲线，而非粗糙折线。
    svg.appendChild(svgPath(svg, 'M4 16 C 40 6, 72 24, 108 12 S 176 4, 196 12', { stroke, strokeWidth: 2 }))
    return
  }
  if (variant === 'arrow') {
    svg.appendChild(svgPath(svg, 'M6 13 H 176', { stroke, strokeWidth: 2 }))
    svg.appendChild(svgPath(svg, 'M162 4 L 176 13 L 162 22', { stroke, strokeWidth: 2 }))
    return
  }
  // 默认下划线：与基线平行的直线，末端略收，稳定利落。
  svg.appendChild(svgPath(svg, 'M4 11 H 196', { stroke, strokeWidth: 2 }))
}

// drawBrandMark 在封面上绘制站点品牌印记。
export function drawBrandMark(svg) {
  if (!svg) return
  svg.innerHTML = ''
  // 朱文山印，山脊留白，底部一笔作水纹。
  const ink = { stroke: 'var(--paper)', strokeWidth: 2.2 }
  svg.appendChild(svgPath(svg, 'M7 3L33 2.5Q37 3 37 7L37.5 33Q37 37 33 37L7 37.5Q3 37 3 33L2.5 7Q3 3 7 3Z', {
    fill: 'var(--seal)', stroke: 'none'
  }))
  svg.appendChild(svgPath(svg, 'M8 25L15 15L20 22M17 26L26 11L32 23M10 30Q20 28 30 29', ink))
  svg.appendChild(svgPath(svg, 'M10 10h2', { ...ink, strokeWidth: 3 }))
}

// 404 迷路动物：一只歪歪的小猫 + 头顶问号气泡。viewBox 0 0 120 120。
// 线条取 --ink / --accent，与全站手绘语言一致；无 SVG 时直接返回不抛错。
function svgEllipse(svg, cx, cy, rx, ry, { stroke, strokeWidth = 1.6, fill = 'none' } = {}) {
  const e = document.createElementNS('http://www.w3.org/2000/svg', 'ellipse')
  e.setAttribute('cx', String(cx))
  e.setAttribute('cy', String(cy))
  e.setAttribute('rx', String(rx))
  e.setAttribute('ry', String(ry))
  e.setAttribute('fill', fill)
  e.setAttribute('stroke', stroke)
  e.setAttribute('stroke-width', String(strokeWidth))
  e.setAttribute('stroke-linecap', 'round')
  return e
}

// svgLine 生成 SVG 线段元素字符串。
function svgLine(svg, x1, y1, x2, y2, { stroke, strokeWidth = 1.6 } = {}) {
  const l = document.createElementNS('http://www.w3.org/2000/svg', 'line')
  l.setAttribute('x1', String(x1)); l.setAttribute('y1', String(y1))
  l.setAttribute('x2', String(x2)); l.setAttribute('y2', String(y2))
  l.setAttribute('stroke', stroke)
  l.setAttribute('stroke-width', String(strokeWidth))
  l.setAttribute('stroke-linecap', 'round')
  return l
}

// 404 空态图：规整线描的小猫（干净几何，不再手绘抖动），克制、安静。
export function drawLostAnimal(svg) {
  if (!svg) return
  svg.innerHTML = ''
  const colors = cssColors(svg)
  const ink = { stroke: colors.ink, strokeWidth: 1.6 }
  const accent = { stroke: colors.accent, strokeWidth: 1.6 }
  // 身体 + 头
  svg.appendChild(svgEllipse(svg, 60, 82, 30, 22, ink))
  svg.appendChild(svgEllipse(svg, 58, 52, 20, 20, ink))
  // 耳朵（规整三角）
  svg.appendChild(svgPath(svg, 'M44 38 L40 22 L56 34', accent))
  svg.appendChild(svgPath(svg, 'M72 34 L88 22 L84 40', accent))
  // 眼睛 + 鼻 + 胡须
  svg.appendChild(svgEllipse(svg, 50, 52, 1.6, 2.4, { ...ink, fill: colors.ink }))
  svg.appendChild(svgEllipse(svg, 66, 52, 1.6, 2.4, { ...ink, fill: colors.ink }))
  svg.appendChild(svgLine(svg, 58, 62, 56, 66, ink))
  svg.appendChild(svgLine(svg, 44, 60, 34, 58, ink))
  svg.appendChild(svgLine(svg, 44, 63, 34, 65, ink))
  svg.appendChild(svgLine(svg, 72, 60, 82, 58, ink))
  svg.appendChild(svgLine(svg, 72, 63, 82, 65, ink))
  // 尾巴
  svg.appendChild(svgPath(svg, 'M88 88 C 104 84, 100 100, 92 100', ink))
  // 问号
  svg.appendChild(svgPath(svg, 'M90 22 A 6 6 0 1 1 99 27 L 96 31 M96 35 V 36', accent))
}

