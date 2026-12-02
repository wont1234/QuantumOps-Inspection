import { ref } from 'vue'

export type ToastStatus = 'pending' | 'success' | 'error' | 'info'

export interface ToastItem {
  id: number
  title: string
  description?: string
  status: ToastStatus
}

const toasts = ref<ToastItem[]>([])
let seq = 1

function removeToast(id: number) {
  toasts.value = toasts.value.filter((item) => item.id !== id)
}

function pushToast(
  input: Omit<ToastItem, 'id'>,
  durationMs = 3200
): number {
  const id = seq++
  toasts.value = [...toasts.value, { id, ...input }].slice(-5)
  if (input.status !== 'pending' && durationMs > 0) {
    setTimeout(() => removeToast(id), durationMs)
  }
  return id
}

function updateToast(
  id: number,
  patch: Partial<Omit<ToastItem, 'id'>>,
  durationMs = 3000
) {
  toasts.value = toasts.value.map((item) =>
    item.id === id ? { ...item, ...patch } : item
  )
  if (patch.status && patch.status !== 'pending' && durationMs > 0) {
    setTimeout(() => removeToast(id), durationMs)
  }
}

export function useToast() {
  return {
    toasts,
    pushToast,
    updateToast,
    removeToast,
    pending: (title: string, description?: string) =>
      pushToast({ title, description, status: 'pending' }, 0),
    success: (title: string, description?: string) =>
      pushToast({ title, description, status: 'success' }),
    error: (title: string, description?: string) =>
      pushToast({ title, description, status: 'error' }, 4200),
    info: (title: string, description?: string) =>
      pushToast({ title, description, status: 'info' })
  }
}
