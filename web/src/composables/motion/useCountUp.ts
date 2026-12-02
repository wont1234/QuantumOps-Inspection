import { onBeforeUnmount, ref, watch, type Ref } from 'vue'

export interface CountUpOptions {
  duration?: number
  decimals?: number
}

export function useCountUp(
  target: Ref<number> | (() => number),
  options: CountUpOptions = {}
): Ref<number> {
  const duration = options.duration ?? 500
  const decimals = options.decimals ?? 0

  const getTarget = (): number => {
    const raw = typeof target === 'function' ? target() : target.value
    return Number.isFinite(raw) ? raw : 0
  }

  const display = ref<number>(getTarget())
  let rafId = 0

  const formatNum = (val: number): number => {
    const factor = 10 ** decimals
    return Math.round(val * factor) / factor
  }

  const animateTo = (nextValue: number) => {
    if (rafId) {
      cancelAnimationFrame(rafId)
      rafId = 0
    }

    const reducedMotion =
      typeof window !== 'undefined' &&
      window.matchMedia?.('(prefers-reduced-motion: reduce)').matches

    if (reducedMotion || duration <= 0) {
      display.value = formatNum(nextValue)
      return
    }

    const startValue = display.value
    const delta = nextValue - startValue
    if (Math.abs(delta) < 0.0001) {
      display.value = formatNum(nextValue)
      return
    }

    const startTime = performance.now()
    const step = (now: number) => {
      const elapsed = now - startTime
      const progress = Math.min(elapsed / duration, 1)
      const eased = 1 - (1 - progress) ** 3
      display.value = formatNum(startValue + delta * eased)
      if (progress < 1) {
        rafId = requestAnimationFrame(step)
      } else {
        display.value = formatNum(nextValue)
        rafId = 0
      }
    }

    rafId = requestAnimationFrame(step)
  }

  watch(getTarget, (val) => {
    animateTo(val)
  }, { immediate: true })

  onBeforeUnmount(() => {
    if (rafId) {
      cancelAnimationFrame(rafId)
      rafId = 0
    }
  })

  return display
}
