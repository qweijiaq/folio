// 涂色页的 flood fill：纯像素操作，不依赖 DOM/Canvas 实例，便于在 node 里单测。
// 输入 ImageData 形态的对象 { width, height, data(0-255 RGBA) }，用迭代栈而非递归，
// 避免大图爆栈；只填充与点击点「颜色相近且在容差内」的连通区域。
//
// 关键取舍：线稿填色要处理抗锯齿与半透明边缘。这里把 alpha=0（完全透明）视为“区域外边缘”，
// 不向下扩散，正好让封闭线稿的线条（不透明）成为天然边界；颜色容差默认 32，
// 高于此视为不同区域，避免颜色从像素级缝隙溢出。

const DEFAULT_TOLERANCE = 32

// pixelIndex 计算像素在图像数据中的偏移量。
function pixelIndex(width, x, y) {
  return (y * width + x) * 4
}

// colorDistance 计算两个颜色之间的近似距离。
function colorDistance(data, i, r, g, b, a) {
  return (
    Math.abs(data[i] - r) +
    Math.abs(data[i + 1] - g) +
    Math.abs(data[i + 2] - b) +
    Math.abs(data[i + 3] - a)
  )
}

// parseColor 把 #rrggbb / #rgb 解析成 {r,g,b}；非法返回 null。
export function parseHexColor(hex) {
  if (typeof hex !== 'string') return null
  let h = hex.trim()
  if (!h.startsWith('#')) return null
  h = h.slice(1)
  if (h.length === 3) h = h.split('').map((c) => c + c).join('')
  if (h.length !== 6 || /[^0-9a-fA-F]/.test(h)) return null
  return {
    r: parseInt(h.slice(0, 2), 16),
    g: parseInt(h.slice(2, 4), 16),
    b: parseInt(h.slice(4, 6), 16)
  }
}

// floodFill 在传入的 imageData 上就地填充，返回被填充的像素数。
// - x/y 为点击点（整数像素）
// - fill 为目标颜色 {r,g,b}，填充后 alpha 置 255
// - tolerance：颜色容差（0-255 的曼哈顿距离之和）
export function floodFill(imageData, x, y, fill, tolerance = DEFAULT_TOLERANCE) {
  if (!imageData) return 0
  const { width, height, data } = imageData
  if (!width || !height || !data) return 0
  x = Math.floor(x)
  y = Math.floor(y)
  if (x < 0 || y < 0 || x >= width || y >= height) return 0
  if (!fill || typeof fill.r !== 'number') return 0

  const start = pixelIndex(width, x, y)
  const sr = data[start]
  const sg = data[start + 1]
  const sb = data[start + 2]
  const sa = data[start + 3]

  // 点击点完全透明：视为区域外，拒绝填充（开放区域边界提示）。
  if (sa === 0) return 0
  // 如果目标色与起点色几乎一致且已不透明，无需填充。
  if (Math.abs(fill.r - sr) + Math.abs(fill.g - sg) + Math.abs(fill.b - sb) === 0 && sa === 255) {
    return 0
  }

  const visited = new Uint8Array(width * height)
  const stack = [x, y]
  let filled = 0

  while (stack.length) {
    const cy = stack.pop()
    const cx = stack.pop()
    if (cx < 0 || cy < 0 || cx >= width || cy >= height) continue
    const flat = cy * width + cx
    if (visited[flat]) continue
    visited[flat] = 1
    const i = flat * 4
    if (colorDistance(data, i, sr, sg, sb, sa) > tolerance) continue
    // 不跨越不透明描边：起点区域是透明背景时上面已拒绝；这里只填相近色区。
    data[i] = fill.r
    data[i + 1] = fill.g
    data[i + 2] = fill.b
    data[i + 3] = 255
    filled++
    stack.push(cx + 1, cy, cx - 1, cy, cx, cy + 1, cx, cy - 1)
  }
  return filled
}
