// 轻量反馈组件状态：toast / confirm / prompt（替代 Element Plus 的 Message/Box）。
import { reactive } from 'vue'

export interface Toast {
  id: number
  msg: string
  type: 'info' | 'success' | 'error' | 'warning'
}

export const toasts = reactive<Toast[]>([])
let seq = 0

export function toast(msg: string, type: Toast['type'] = 'info') {
  const id = ++seq
  toasts.push({ id, msg, type })
  setTimeout(() => {
    const i = toasts.findIndex((t) => t.id === id)
    if (i >= 0) toasts.splice(i, 1)
  }, 3500)
}

export const confirmState = reactive({
  open: false,
  title: '',
  text: '',
  resolve: null as null | ((v: boolean) => void),
})

export function confirmDialog(text: string, title = '确认'): Promise<boolean> {
  confirmState.open = true
  confirmState.title = title
  confirmState.text = text
  return new Promise((resolve) => {
    confirmState.resolve = resolve
  })
}

export function settleConfirm(v: boolean) {
  confirmState.open = false
  confirmState.resolve?.(v)
  confirmState.resolve = null
}

export const promptState = reactive({
  open: false,
  title: '',
  label: '',
  value: '',
  required: false,
  resolve: null as null | ((v: string | null) => void),
})

export function promptDialog(label: string, title = '', value = '', required = false): Promise<string | null> {
  promptState.open = true
  promptState.title = title
  promptState.label = label
  promptState.value = value
  promptState.required = required
  return new Promise((resolve) => {
    promptState.resolve = resolve
  })
}

export function settlePrompt(v: string | null) {
  promptState.open = false
  promptState.resolve?.(v)
  promptState.resolve = null
}
