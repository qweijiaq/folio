import { describe, expect, it } from 'vitest'
import { temperatureLevel } from './useReadingTemperature.js'

describe('temperatureLevel', () => {
  it('进度打底：0–3 档', () => {
    expect(temperatureLevel(0, 0)).toBe(0)
    expect(temperatureLevel(0.1, 0)).toBe(0)
    expect(temperatureLevel(0.4, 0)).toBe(1)
    expect(temperatureLevel(0.7, 0)).toBe(2)
    expect(temperatureLevel(0.999, 0)).toBe(3)
  })

  it('停留 ≥20 秒加一档，封顶 4', () => {
    expect(temperatureLevel(0, 20)).toBe(1)
    expect(temperatureLevel(0.7, 20)).toBe(3)
    expect(temperatureLevel(1, 20)).toBe(4)
    expect(temperatureLevel(1, 999)).toBe(4)
  })

  it('边界与非法入参收敛', () => {
    expect(temperatureLevel(-1, -5)).toBe(0)
    expect(temperatureLevel(NaN, NaN)).toBe(0)
    expect(temperatureLevel(2, 0)).toBe(3)
  })
})
