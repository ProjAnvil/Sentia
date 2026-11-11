// 轻量反馈组件状态：toast / confirm / prompt（替代 Element Plus 的 Message/Box）。
// confirm/prompt 采用队列化（P0-3）：旧实现是模块级单例，第二个调用会覆盖
// resolve，导致第一个 Promise 永不 settle、调用方 await 永久挂起。
// 排队（而非 reject 旧的）：后开的确认代表用户显式意图，不该被静默取消；
// 逐个显示，保证所有挂起 Promise 都正确 settle。
//
// toast 增强（P2-3）：按类型分寿命 + 动作插槽 + 3s 内同文本同类型合并计数
// （×2）+ 同屏上限 5 条（超出丢弃最旧的非 error）。
// 第三参双形态：裸字符串 = 错误码（错误码规格 §5.3 toast(msg,type,code)，
// FeedbackHost 渲染 data-code）；对象 = P2-3 的 duration/action 扩展（可带
// code）。旧调用两种形态均兼容。
import { reactive } from 'vue'

export interface ToastAction {
  label: string
  onClick: () => void
}

export interface Toast {
  id: number
  msg: string
  type: 'info' | 'success' | 'error' | 'warning'
  count: number
  code?: string
  action?: ToastAction
  leaving?: boolean
  bornAt: number
}

export const toasts = reactive<Toast[]>([])
let seq = 0

const TOAST_DURATION: Record<Toast['type'], number> = {
  success: 2500,
  info: 3500,
  warning: 5000,
  error: 8000,
}
const TOAST_MAX = 5
const DEDUP_WINDOW = 3000
const LEAVE_MS = 150 // 退出过渡时长（style.css .toast-item）

const timers = new Map<number, ReturnType<typeof setTimeout>>()

function clearTimer(id: number) {
  const t = timers.get(id)
  if (t) clearTimeout(t)
  timers.delete(id)
}

// 淡出 → 移除（150ms 过渡，prefers-reduced-motion 下由 CSS 归零）
function dismiss(id: number, immediate = false) {
  const t = toasts.find((x) => x.id === id)
  if (!t) return
  clearTimer(id)
  if (immediate) {
    const i = toasts.findIndex((x) => x.id === id)
    if (i >= 0) toasts.splice(i, 1)
    return
  }
  t.leaving = true
  timers.set(id, setTimeout(() => {
    const i = toasts.findIndex((x) => x.id === id)
    if (i >= 0) toasts.splice(i, 1)
    timers.delete(id)
  }, LEAVE_MS))
}

function armRemoval(t: Toast, duration: number) {
  clearTimer(t.id)
  timers.set(t.id, setTimeout(() => dismiss(t.id), duration))
}

export function toast(
  msg: string,
  type: Toast['type'] = 'info',
  opts?: { duration?: number; action?: ToastAction; code?: string } | string,
) {
  const o = typeof opts === 'object' ? opts : undefined
  const code = typeof opts === 'string' ? opts : o?.code
  const now = Date.now()
  // 去重：3s 内同文本同类型合并，计数 ×2 并重置寿命。
  // code 语义（错误码规格 §6.2 断码前提）：双方都带码且不同码 → 视为不同
  // 错误各自成条（防先到条目吞掉后到的 data-code）；任一方无码 → 仍合并，
  // 并把码补给裸条目。后者必要：拦截器（带码 toast）与视图 catch（裸
  // errMsg toast）对同一错误会各发一次，无码也分条会把一条错误显示成两条。
  const existing = toasts.find(
    (t) => t.msg === msg && t.type === type && !t.leaving && now - t.bornAt < DEDUP_WINDOW
      && (t.code === code || !t.code || !code),
  )
  if (existing) {
    existing.count++
    existing.bornAt = now
    if (!existing.code && code) existing.code = code
    armRemoval(existing, o?.duration ?? TOAST_DURATION[type])
    return
  }
  // 上限：同屏 5 条，超出丢弃最旧的非 error；全是 error 时丢弃新 toast
  if (toasts.filter((t) => !t.leaving).length >= TOAST_MAX) {
    const idx = toasts.findIndex((t) => !t.leaving && t.type !== 'error')
    if (idx < 0) return
    dismiss(toasts[idx].id, true)
  }
  const t: Toast = { id: ++seq, msg, type, count: 1, code, action: o?.action, bornAt: now }
  toasts.push(t)
  armRemoval(t, o?.duration ?? TOAST_DURATION[type])
}

export interface ConfirmItem {
  id: number
  title: string
  text: string
  confirmText: string
  cancelText: string
  tone: 'primary' | 'danger' // danger → 确认按钮 btn-error
  resolve: (v: boolean) => void
}

export const confirmQueue = reactive<ConfirmItem[]>([])
let confirmSeq = 0

// 对外 API 向后兼容：旧调用 confirmDialog(text, title?) 不变；
// 新增 opts 支持 danger 文案与按钮定制。
export function confirmDialog(
  text: string,
  title = '确认',
  opts?: { confirmText?: string; cancelText?: string; tone?: 'primary' | 'danger' },
): Promise<boolean> {
  return new Promise((resolve) => {
    confirmQueue.push({
      id: ++confirmSeq,
      title,
      text,
      confirmText: opts?.confirmText || '确定',
      cancelText: opts?.cancelText || '取消',
      tone: opts?.tone || 'primary',
      resolve,
    })
  })
}

// settle 队首：resolve 后若有排队项，FeedbackHost 渲染的队首自动切换为下一项
export function settleConfirm(v: boolean) {
  const item = confirmQueue.shift()
  if (item) item.resolve(v)
}

export interface PromptItem {
  id: number
  title: string
  label: string
  value: string
  required: boolean
  resolve: (v: string | null) => void
}

export const promptQueue = reactive<PromptItem[]>([])
let promptSeq = 0

export function promptDialog(label: string, title = '', value = '', required = false): Promise<string | null> {
  return new Promise((resolve) => {
    promptQueue.push({ id: ++promptSeq, title, label, value, required, resolve })
  })
}

export function settlePrompt(v: string | null) {
  const item = promptQueue.shift()
  if (item) item.resolve(v)
}
