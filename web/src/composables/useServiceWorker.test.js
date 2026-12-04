import { describe, expect, it } from 'vitest'
import { shouldRegisterServiceWorker } from './useServiceWorker.js'

describe('shouldRegisterServiceWorker', () => {
  it('仅生产环境注册', () => {
    const original = globalThis.navigator
    Object.defineProperty(globalThis, 'navigator', { value: { serviceWorker: {} }, configurable: true })
    expect(shouldRegisterServiceWorker({ PROD: true })).toBe(true)
    expect(shouldRegisterServiceWorker({ MODE: 'production' })).toBe(true)
    expect(shouldRegisterServiceWorker({ PROD: false, MODE: 'development' })).toBe(false)
    Object.defineProperty(globalThis, 'navigator', { value: original, configurable: true })
  })
})
