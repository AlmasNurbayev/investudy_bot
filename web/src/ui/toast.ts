// Всплывающие уведомления. Хранилище — на уровне модуля, без провайдера: показать можно из
// любого обработчика (toast.success(...)), рисует их <Toaster />.
import { useSyncExternalStore } from 'react'

interface ToastItem {
  id: number
  tone: 'success' | 'error'
  text: string
}

let items: ToastItem[] = []
let nextId = 1
const listeners = new Set<() => void>()

function emit() {
  for (const l of listeners) l()
}

export function dismissToast(id: number) {
  items = items.filter((t) => t.id !== id)
  emit()
}

function show(tone: ToastItem['tone'], text: string) {
  const id = nextId++
  items = [...items, { id, tone, text }]
  emit()
  // Ошибку держим дольше: её нужно успеть прочитать.
  setTimeout(() => dismissToast(id), tone === 'error' ? 8000 : 4000)
}

export const toast = {
  success: (text: string) => show('success', text),
  error: (text: string) => show('error', text),
}

export function useToasts(): ToastItem[] {
  return useSyncExternalStore(
    (l) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
    () => items,
  )
}
