import type { Directive, DirectiveBinding } from 'vue'

export interface RevealOptions {
  delay?: number
  index?: number
}

type RevealValue = number | RevealOptions | undefined

const observerMap = new WeakMap<HTMLElement, IntersectionObserver>()

function resolveDelay(binding: DirectiveBinding<RevealValue>): number {
  const val = binding.value
  if (typeof val === 'number' && Number.isFinite(val)) {
    return Math.max(0, val) * 40
  }
  if (typeof val === 'object' && val !== null) {
    if (typeof val.delay === 'number' && Number.isFinite(val.delay)) {
      return Math.max(0, val.delay)
    }
    if (typeof val.index === 'number' && Number.isFinite(val.index)) {
      return Math.max(0, val.index) * 40
    }
  }
  return 0
}

export const vReveal: Directive<HTMLElement, RevealValue> = {
  mounted(el, binding) {
    const reduced =
      typeof window !== 'undefined' &&
      window.matchMedia?.('(prefers-reduced-motion: reduce)').matches

    if (reduced || typeof IntersectionObserver === 'undefined') {
      el.classList.add('reveal-visible')
      return
    }

    const delayMs = resolveDelay(binding)
    el.classList.add('reveal-init')
    if (delayMs > 0) {
      el.style.transitionDelay = `${delayMs}ms`
    }

    const observer = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (entry.isIntersecting) {
            el.classList.remove('reveal-init')
            el.classList.add('reveal-visible')
            observer.unobserve(el)
            observer.disconnect()
            observerMap.delete(el)
            break
          }
        }
      },
      { threshold: 0.08, rootMargin: '0px 0px -16px 0px' }
    )

    observer.observe(el)
    observerMap.set(el, observer)
  },
  unmounted(el) {
    const observer = observerMap.get(el)
    if (observer) {
      observer.disconnect()
      observerMap.delete(el)
    }
  }
}
