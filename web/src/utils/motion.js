// prefersReducedMotion 判断用户是否偏好减少动效。
export function prefersReducedMotion() {
  return typeof window !== 'undefined'
    && typeof window.matchMedia === 'function'
    && window.matchMedia('(prefers-reduced-motion: reduce)').matches
}

// scrollBehavior 根据动效偏好返回滚动行为。
export function scrollBehavior() {
  return prefersReducedMotion() ? 'auto' : 'smooth'
}
