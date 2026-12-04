import { describe, expect, it } from 'vitest'
import { floodFill, parseHexColor } from './floodfill.js'

// 构造一个 w×h 的全透明或全不透明图像，便于断言区域填充。
function makeImage(w, h, rgba) {
  const data = new Uint8ClampedArray(w * h * 4)
  for (let i = 0; i < w * h; i++) {
    data[i * 4] = rgba[0]
    data[i * 4 + 1] = rgba[1]
    data[i * 4 + 2] = rgba[2]
    data[i * 4 + 3] = rgba[3]
  }
  return { width: w, height: h, data }
}

describe('parseHexColor', () => {
  it('支持 #rrggbb 与 #rgb，非法返回 null', () => {
    expect(parseHexColor('#2f4f9e')).toEqual({ r: 47, g: 79, b: 158 })
    expect(parseHexColor('#fff')).toEqual({ r: 255, g: 255, b: 255 })
    expect(parseHexColor('2f4f9e')).toBeNull()
    expect(parseHexColor('#gggggg')).toBeNull()
    expect(parseHexColor(123)).toBeNull()
  })
})

describe('floodFill', () => {
  it('填充不透明连通区域，返回像素数并置为不透明目标色', () => {
    const img = makeImage(4, 4, [255, 255, 255, 255])
    const fill = { r: 255, g: 0, b: 0 }
    const filled = floodFill(img, 0, 0, fill, 32)
    expect(filled).toBe(16)
    expect(img.data[0]).toBe(255)
    expect(img.data[1]).toBe(0)
    expect(img.data[3]).toBe(255)
  })

  it('点击完全透明像素不填充（开放区域）', () => {
    const img = makeImage(3, 3, [0, 0, 0, 0])
    expect(floodFill(img, 1, 1, { r: 255, g: 0, b: 0 })).toBe(0)
  })

  it('不越过不透明描边边界', () => {
    // 5x1 图像：白-黑-白-白-白，黑色是描边；从最左填充不应影响右侧。
    const img = {
      width: 5,
      height: 1,
      data: new Uint8ClampedArray([
        255, 255, 255, 255,
        0, 0, 0, 255,
        255, 255, 255, 255,
        255, 255, 255, 255,
        255, 255, 255, 255
      ])
    }
    const filled = floodFill(img, 0, 0, { r: 0, g: 128, b: 0 }, 32)
    expect(filled).toBe(1) // 只填了第一个像素，被黑色描边挡住
    expect(img.data[4 * 2]).toBe(255) // 右侧仍是白色
  })

  it('越界坐标与无效输入返回 0', () => {
    const img = makeImage(2, 2, [255, 255, 255, 255])
    expect(floodFill(img, -1, 0, { r: 0, g: 0, b: 0 })).toBe(0)
    expect(floodFill(img, 5, 5, { r: 0, g: 0, b: 0 })).toBe(0)
    expect(floodFill(null, 0, 0, { r: 0, g: 0, b: 0 })).toBe(0)
    expect(floodFill(img, 0, 0, null)).toBe(0)
  })

  it('重复填同一颜色不再计数', () => {
    const img = makeImage(3, 3, [10, 20, 30, 255])
    const fill = { r: 10, g: 20, b: 30 }
    expect(floodFill(img, 1, 1, fill, 32)).toBe(0)
  })
})
