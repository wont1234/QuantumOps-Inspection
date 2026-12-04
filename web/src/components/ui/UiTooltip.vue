<template>
  <span
    ref="triggerRef"
    class="inline-flex items-center max-w-full"
    @mouseenter="openWithDelay"
    @mouseleave="closeTooltip"
    @focusin="openImmediately"
    @focusout="closeTooltip"
  >
    <slot />
    <Teleport to="body">
      <Transition name="ui-tooltip-fade">
        <div
          v-if="visible && content"
          ref="tooltipRef"
          role="tooltip"
          :style="floatingStyle"
          class="pointer-events-none fixed z-[9999] max-w-[320px] rounded-[6px] border border-zinc-800 bg-[#18181B] px-2.5 py-1.5 text-[11.5px] font-medium leading-tight text-white shadow-[var(--shadow-md)] whitespace-nowrap"
        >
          <span class="block truncate">{{ content }}</span>
          <span
            aria-hidden="true"
            class="absolute h-1.5 w-1.5 rotate-45 bg-[#18181B]"
            :style="arrowStyle"
          />
        </div>
      </Transition>
    </Teleport>
  </span>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, type CSSProperties } from 'vue'

export type TooltipPlacement = 'top' | 'bottom' | 'left' | 'right' | 'auto'

const props = withDefaults(
  defineProps<{
    content: string
    placement?: TooltipPlacement
    delay?: number
    offset?: number
  }>(),
  {
    placement: 'top',
    delay: 80,
    offset: 8
  }
)

const triggerRef = ref<HTMLElement | null>(null)
const tooltipRef = ref<HTMLElement | null>(null)
const visible = ref(false)
const pos = ref({ top: -9999, left: -9999 })
const resolvedSide = ref<'top' | 'bottom' | 'left' | 'right'>('top')
const arrowOffset = ref({ left: '50%', top: '50%' })

let openTimer: ReturnType<typeof setTimeout> | undefined
const VIEWPORT_PADDING = 8

const floatingStyle = computed<CSSProperties>(() => ({
  top: `${pos.value.top}px`,
  left: `${pos.value.left}px`
}))

const arrowStyle = computed<CSSProperties>(() => {
  switch (resolvedSide.value) {
    case 'right':
      return {
        left: '-3.5px',
        top: arrowOffset.value.top,
        transform: 'translateY(-50%) rotate(45deg)',
        borderLeft: '1px solid #27272A',
        borderBottom: '1px solid #27272A'
      }
    case 'left':
      return {
        right: '-3.5px',
        top: arrowOffset.value.top,
        transform: 'translateY(-50%) rotate(45deg)',
        borderRight: '1px solid #27272A',
        borderTop: '1px solid #27272A'
      }
    case 'bottom':
      return {
        top: '-3.5px',
        left: arrowOffset.value.left,
        transform: 'translateX(-50%) rotate(45deg)',
        borderLeft: '1px solid #27272A',
        borderTop: '1px solid #27272A'
      }
    case 'top':
    default:
      return {
        bottom: '-3.5px',
        left: arrowOffset.value.left,
        transform: 'translateX(-50%) rotate(45deg)',
        borderRight: '1px solid #27272A',
        borderBottom: '1px solid #27272A'
      }
  }
})

const clamp = (value: number, min: number, max: number) => Math.min(Math.max(value, min), Math.max(min, max))

const updatePosition = async () => {
  await nextTick()
  if (!triggerRef.value || !tooltipRef.value) return

  const triggerRect = triggerRef.value.getBoundingClientRect()
  const tipRect = tooltipRef.value.getBoundingClientRect()
  const vw = window.innerWidth
  const vh = window.innerHeight
  const gap = props.offset

  const space = {
    top: triggerRect.top - VIEWPORT_PADDING,
    bottom: vh - triggerRect.bottom - VIEWPORT_PADDING,
    left: triggerRect.left - VIEWPORT_PADDING,
    right: vw - triggerRect.right - VIEWPORT_PADDING
  }

  let side: 'top' | 'bottom' | 'left' | 'right' =
    props.placement === 'auto' ? 'top' : props.placement

  if (props.placement === 'auto') {
    const order: ('right' | 'top' | 'bottom' | 'left')[] = ['right', 'top', 'bottom', 'left']
    side =
      order.find((candidate) =>
        candidate === 'left' || candidate === 'right'
          ? space[candidate] >= tipRect.width + gap
          : space[candidate] >= tipRect.height + gap
      ) || 'right'
  } else {
    if (side === 'left' && space.left < tipRect.width + gap && space.right >= tipRect.width + gap) {
      side = 'right'
    } else if (side === 'right' && space.right < tipRect.width + gap && space.left >= tipRect.width + gap) {
      side = 'left'
    } else if (side === 'top' && space.top < tipRect.height + gap && space.bottom >= tipRect.height + gap) {
      side = 'bottom'
    } else if (side === 'bottom' && space.bottom < tipRect.height + gap && space.top >= tipRect.height + gap) {
      side = 'top'
    }
  }

  let top = 0
  let left = 0

  if (side === 'right') {
    left = triggerRect.right + gap
    top = triggerRect.top + (triggerRect.height - tipRect.height) / 2
  } else if (side === 'left') {
    left = triggerRect.left - tipRect.width - gap
    top = triggerRect.top + (triggerRect.height - tipRect.height) / 2
  } else if (side === 'bottom') {
    top = triggerRect.bottom + gap
    left = triggerRect.left + (triggerRect.width - tipRect.width) / 2
  } else {
    top = triggerRect.top - tipRect.height - gap
    left = triggerRect.left + (triggerRect.width - tipRect.width) / 2
  }

  const clampedLeft = clamp(left, VIEWPORT_PADDING, vw - tipRect.width - VIEWPORT_PADDING)
  const clampedTop = clamp(top, VIEWPORT_PADDING, vh - tipRect.height - VIEWPORT_PADDING)

  const triggerCenterX = triggerRect.left + triggerRect.width / 2
  const triggerCenterY = triggerRect.top + triggerRect.height / 2

  arrowOffset.value = {
    left: `${clamp(triggerCenterX - clampedLeft, 10, Math.max(10, tipRect.width - 10))}px`,
    top: `${clamp(triggerCenterY - clampedTop, 8, Math.max(8, tipRect.height - 8))}px`
  }

  resolvedSide.value = side
  pos.value = { top: Math.round(clampedTop), left: Math.round(clampedLeft) }
}

const handleViewportChange = () => {
  closeTooltip()
}

const bindListeners = () => {
  window.addEventListener('scroll', handleViewportChange, true)
  window.addEventListener('resize', handleViewportChange)
}

const unbindListeners = () => {
  window.removeEventListener('scroll', handleViewportChange, true)
  window.removeEventListener('resize', handleViewportChange)
}

const show = async () => {
  if (!props.content) return
  visible.value = true
  bindListeners()
  await updatePosition()
}

const openWithDelay = () => {
  if (openTimer) clearTimeout(openTimer)
  openTimer = setTimeout(() => {
    void show()
  }, props.delay)
}

const openImmediately = () => {
  if (openTimer) clearTimeout(openTimer)
  void show()
}

const closeTooltip = () => {
  if (openTimer) {
    clearTimeout(openTimer)
    openTimer = undefined
  }
  visible.value = false
  unbindListeners()
}

onBeforeUnmount(() => {
  closeTooltip()
})
</script>

<style scoped>
.ui-tooltip-fade-enter-active,
.ui-tooltip-fade-leave-active {
  transition: opacity 0.12s ease, transform 0.12s ease;
}

.ui-tooltip-fade-enter-from,
.ui-tooltip-fade-leave-to {
  opacity: 0;
  transform: scale(0.97);
}
</style>
