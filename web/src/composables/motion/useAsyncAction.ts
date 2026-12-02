import { onBeforeUnmount, ref, type Ref } from 'vue'

export type AsyncActionStatus = 'idle' | 'pending' | 'success' | 'fail'

export interface UseAsyncActionReturn<TArgs extends unknown[], TResult> {
  status: Ref<AsyncActionStatus>
  error: Ref<string>
  execute: (...args: TArgs) => Promise<TResult | undefined>
  reset: () => void
}

function extractMessage(err: unknown): string {
  if (err instanceof Error) return err.message
  if (typeof err === 'string') return err
  if (typeof err === 'object' && err !== null) {
    const record = err as Record<string, unknown>
    if (typeof record.message === 'string') return record.message
  }
  return '操作失败，请稍后重试'
}

export function useAsyncAction<TArgs extends unknown[], TResult = void>(
  fn: (...args: TArgs) => Promise<TResult>,
  resetSuccessMs = 1800
): UseAsyncActionReturn<TArgs, TResult> {
  const status = ref<AsyncActionStatus>('idle')
  const error = ref<string>('')
  let resetTimer: ReturnType<typeof setTimeout> | null = null

  const clearResetTimer = () => {
    if (resetTimer !== null) {
      clearTimeout(resetTimer)
      resetTimer = null
    }
  }

  const reset = () => {
    clearResetTimer()
    status.value = 'idle'
    error.value = ''
  }

  const execute = async (...args: TArgs): Promise<TResult | undefined> => {
    clearResetTimer()
    status.value = 'pending'
    error.value = ''
    try {
      const result = await fn(...args)
      status.value = 'success'
      if (resetSuccessMs > 0) {
        resetTimer = setTimeout(() => {
          if (status.value === 'success') {
            status.value = 'idle'
          }
        }, resetSuccessMs)
      }
      return result
    } catch (err: unknown) {
      status.value = 'fail'
      error.value = extractMessage(err)
      return undefined
    }
  }

  onBeforeUnmount(() => {
    clearResetTimer()
  })

  return {
    status,
    error,
    execute,
    reset
  }
}
