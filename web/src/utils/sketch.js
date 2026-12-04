import rough from 'roughjs'
import { HAND_FONT_STACK } from './fonts'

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

export function hashSeed(value) {
  const text = String(value ?? 'folio')
  let h = 2166136261
  for (let i = 0; i < text.length; i += 1) {
    h ^= text.charCodeAt(i)
    h = Math.imul(h, 16777619)
  }
  return h >>> 0
}

function cssColors(el) {
  const style = getComputedStyle(el)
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

function firstGlyph(value) {
  const chars = Array.from(String(value || '').trim())
  if (!chars.length) return '·'
  const char = chars[0]
  return /[a-z]/.test(char) ? char.toUpperCase() : char
}

function displayScale(canvas) {
  const width = canvas.getBoundingClientRect().width || canvas.clientWidth || canvas.width
  return canvas.width / Math.max(width, 1)
}

function clamp(value, min, max) {
  return Math.min(max, Math.max(min, value))
}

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

function truncateCanvasText(ctx, text, maxWidth) {
  if (ctx.measureText(text).width <= maxWidth) return text
  const chars = Array.from(text)
  while (chars.length && ctx.measureText(chars.join('') + '…').width > maxWidth) chars.pop()
  return chars.join('') + '…'
}

const coverHandFont = HAND_FONT_STACK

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

// 封面：一张安静的索引卡，只保留标题、摘要、标签和一笔强调色。
export function drawCover(canvas, {
  seed = 'folio',
  kind = 'article',
  label = '',
  abstract = '',
  tags = [],
  category = '',
  tintOffset = 0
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
  // tintOffset 只在 4 色 tint 之间轮转一位（可选，默认 0 与既有行为完全一致），
  // 绝不改标题/标签排版与 seed，保证同一篇的文字永远不变。
  const tintIndex = (((h + (Number(tintOffset) || 0)) % colors.tints.length) + colors.tints.length) % colors.tints.length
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

  ctx.save()
  ctx.globalAlpha = 0.86
  ctx.fillStyle = colors.surface
  roundRectPath(ctx, cardX, cardY, cardW, cardH, Math.round(width * 0.015))
  ctx.fill()
  ctx.restore()

  // 卡框交给 rough：手绘抖动是这套视觉的签名，以前只有一个 roundRect 描边。
  // seed 由文档 id 派生，同一篇每次重绘的抖动一致，不会一刷新就变一张脸。
  const rc = rough.canvas(canvas)
  rc.rectangle(cardX, cardY, cardW, cardH, {
    stroke: colors.line,
    strokeWidth: Math.max(1, 1.2 * scale),
    roughness: 1.2,
    bowing: 0.8,
    seed: (h % 90000) + 11
  })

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
  const shownTitleLines = titleLines.slice(0, layout.titleLines)
  if (shownTitleLines.length && shownTitleLines.length < titleLines.length) {
    const last = shownTitleLines.length - 1
    shownTitleLines[last] = truncateCanvasText(ctx, shownTitleLines[last] + '…', textW)
  }
  shownTitleLines.forEach((line, index) => {
    ctx.fillText(line, textX, titleStart + index * titleLineHeight)
  })

  if (abstractText && abstractStart !== null) {
    ctx.font = `${abstractSize}px ${coverHandFont}`
    ctx.fillStyle = colors.inkSoft
    ctx.globalAlpha = 0.88
    // 摘要最多两行：卡面上三行小字就成灰雾了，宁可截；极窄画布上再减到 1 行或 0 行。
    const shownAbstractLines = abstractLines.slice(0, layout.abstractLines)
    if (shownAbstractLines.length && shownAbstractLines.length < abstractLines.length) {
      const last = shownAbstractLines.length - 1
      shownAbstractLines[last] = truncateCanvasText(ctx, shownAbstractLines[last] + '…', textW)
    }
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
  ctx.fillStyle = colors.tints[h % colors.tints.length]
  ctx.fillRect(0, 0, size, size)

  const rc = rough.canvas(canvas)
  const scale = displayScale(canvas)
  const ringWidth = Math.min(18, Math.max(2.4, 1.25 * scale))
  rc.circle(size / 2, size / 2, size * 0.82, {
    stroke: colors.ink,
    strokeWidth: ringWidth,
    roughness: 1.5,
    bowing: 0.8,
    seed: (h % 90000) + 3
  })

  ctx.fillStyle = h % 4 === 0 ? colors.accent : colors.ink
  ctx.font = `500 ${Math.round(size * 0.44)}px ${coverHandFont}`
  ctx.textAlign = 'center'
  ctx.textBaseline = 'middle'
  ctx.fillText(firstGlyph(label || seed), size / 2, size * 0.53)
}

export function drawAccent(svg, variant = 'underline', tone = 'accent') {
  if (!svg) return
  svg.innerHTML = ''
  const colors = cssColors(svg)
  const stroke = tone === 'ink' ? colors.ink : colors.accent
  const rc = rough.svg(svg)
  const opts = { stroke, strokeWidth: 1.8, roughness: 2, bowing: 1.4, seed: 17 }

  if (variant === 'circle') {
    svg.appendChild(rc.ellipse(100, 40, 168, 60, opts))
    return
  }
  if (variant === 'squiggle') {
    svg.appendChild(
      rc.curve(
        [
          [4, 17],
          [32, 5],
          [64, 18],
          [96, 5],
          [128, 18],
          [160, 5],
          [196, 15]
        ],
        opts
      )
    )
    return
  }
  if (variant === 'arrow') {
    svg.appendChild(rc.line(6, 15, 174, 9, opts))
    svg.appendChild(rc.line(174, 9, 156, 3, opts))
    svg.appendChild(rc.line(174, 9, 158, 17, opts))
    return
  }
  svg.appendChild(rc.line(4, 12, 196, 7, opts))
}

export function drawBrandMark(svg) {
  if (!svg) return
  svg.innerHTML = ''
  const colors = cssColors(svg)
  const rc = rough.svg(svg)
  const base = { stroke: colors.ink, strokeWidth: 1.8, roughness: 1.6, bowing: 0.8, seed: 7 }
  svg.appendChild(rc.circle(20, 20, 26, base))
  svg.appendChild(rc.line(14, 27, 27, 12, { ...base, stroke: colors.accent, seed: 13 }))
}

// 404 迷路动物：一只歪歪的小猫 + 头顶问号气泡。viewBox 0 0 120 120。
// 线条取 --ink / --accent，与全站手绘语言一致；无 SVG 时直接返回不抛错。
export function drawLostAnimal(svg) {
  if (!svg) return
  svg.innerHTML = ''
  const colors = cssColors(svg)
  const rc = rough.svg(svg)
  const ink = { stroke: colors.ink, strokeWidth: 1.6, roughness: 1.8, bowing: 1.2, seed: 24 }
  const accent = { ...ink, stroke: colors.accent, seed: 41 }
  // 身体 + 圆脑袋
  svg.appendChild(rc.ellipse(60, 80, 58, 44, ink))
  svg.appendChild(rc.circle(58, 52, 40, ink))
  // 两只耳朵（三角形，故意不对称）
  svg.appendChild(rc.linearPath(
    [
      [42, 38],
      [38, 20],
      [54, 32]
    ],
    accent
  ))
  svg.appendChild(rc.linearPath(
    [
      [70, 33],
      [86, 20],
      [82, 40]
    ],
    accent
  ))
  // 眼睛 + 胡须
  svg.appendChild(rc.circle(50, 52, 4, { ...ink, seed: 3 }))
  svg.appendChild(rc.circle(66, 52, 4, { ...ink, seed: 5 }))
  svg.appendChild(rc.line(60, 60, 58, 64, { ...ink, seed: 9 }))
  svg.appendChild(rc.line(44, 60, 34, 58, { ...ink, seed: 11 }))
  svg.appendChild(rc.line(44, 63, 34, 65, { ...ink, seed: 13 }))
  svg.appendChild(rc.line(72, 60, 82, 58, { ...ink, seed: 15 }))
  svg.appendChild(rc.line(72, 63, 82, 65, { ...ink, seed: 17 }))
  // 尾巴
  svg.appendChild(rc.curve(
    [
      [88, 86],
      [104, 82],
      [100, 98]
    ],
    ink
  ))
  // 头顶问号气泡
  svg.appendChild(rc.circle(96, 26, 26, { ...accent, seed: 31 }))
  svg.appendChild(rc.linearPath(
    [
      [90, 20],
      [96, 16],
      [102, 20],
      [96, 25],
      [96, 30]
    ],
    { ...accent, strokeWidth: 2, seed: 33 }
  ))
}

