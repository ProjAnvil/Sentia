// Lightweight feedback component state: toast / confirm / prompt (replacing Element Plus Message/Box).
// confirm/prompt are queued (P0-3): the old implementation was a module-level singleton, so a second call would overwrite
// the resolve, leaving the first Promise forever unsettled and the caller's await permanently hung.
// Queue them (rather than rejecting the old one): a later confirm represents explicit user intent and must not be silently cancelled;
// show them one by one so every pending Promise settles correctly.
//
// Toast enhancements (P2-3): per-type lifetimes + action slot + merging of same text/type within 3s with a
// counter (×2) + on-screen cap of 5 (beyond that drop the oldest non-error).
// The third argument has two shapes: a bare string = error code (error-code spec §5.3 toast(msg,type,code),
// FeedbackHost renders data-code); an object = the P2-3 duration/action extension (may carry a
// code). Legacy calls work with either shape.
import { reactive } from 'vue'
import { i18n } from '../i18n'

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

// Echo window (UIUX-A): the axios interceptor and the view-level catch fire
// one toast each for the SAME failed request within the same tick — that pair
// is one logical failure, not two. Merges arriving inside this window refresh
// the toast without incrementing the counter; a genuine repeat (human retry,
// far above this interval) still counts. The ×2 badge was shown on every
// operation failure before this.
const ECHO_WINDOW = 150
const DEDUP_WINDOW = 3000
const LEAVE_MS = 150 // leave-transition duration (style.css .toast-item)

const timers = new Map<number, ReturnType<typeof setTimeout>>()

function clearTimer(id: number) {
  const t = timers.get(id)
  if (t) clearTimeout(t)
  timers.delete(id)
}

// Fade out → remove (150ms transition; zeroed by CSS under prefers-reduced-motion).
// Exported for the FeedbackHost close button (review #7: explicit manual dismiss).
export function dismiss(id: number, immediate = false) {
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
  // Dedup: same text/type within 3s merges, counter ×2 and lifetime reset.
  // code semantics (error-code spec §6.2 code-mismatch premise): both sides carrying codes that differ → treated as
  // distinct errors, each with its own item (prevents an earlier item from swallowing a later data-code); if either side has no code → still merge,
  // and backfill the code onto the bare item. The latter matters: the interceptor (coded toast) and the view's catch (bare
  // errMsg toast) each fire once for the same error; splitting uncoded items too would show one error as two.
  const existing = toasts.find(
    (t) => t.msg === msg && t.type === type && !t.leaving && now - t.bornAt < DEDUP_WINDOW
      && (t.code === code || !t.code || !code),
  )
  if (existing) {
    if (now - existing.bornAt >= ECHO_WINDOW) existing.count++
    existing.bornAt = now
    if (!existing.code && code) existing.code = code
    armRemoval(existing, o?.duration ?? TOAST_DURATION[type])
    return
  }
  // Cap: 5 on screen; beyond that drop the oldest non-error; if all are errors, drop the new toast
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
  tone: 'primary' | 'danger' // danger → confirm button btn-error
  resolve: (v: boolean) => void
}

export const confirmQueue = reactive<ConfirmItem[]>([])
let confirmSeq = 0

// Public API stays backward compatible: legacy confirmDialog(text, title?) is unchanged;
// the new opts adds danger copy and button customization.
// i18n (P1 Task 6): the zh defaults (dialog title + confirm/cancel button fallbacks) moved to
// common.confirmTitle/ok/cancel — zh values are byte-identical to the retired hardcodes
// (confirm-dialog.spec asserts the cancel button).
export function confirmDialog(
  text: string,
  title: string = i18n.global.t('common.confirmTitle'),
  opts?: { confirmText?: string; cancelText?: string; tone?: 'primary' | 'danger' },
): Promise<boolean> {
  return new Promise((resolve) => {
    confirmQueue.push({
      id: ++confirmSeq,
      title,
      text,
      confirmText: opts?.confirmText || i18n.global.t('common.ok'),
      cancelText: opts?.cancelText || i18n.global.t('common.cancel'),
      tone: opts?.tone || 'primary',
      resolve,
    })
  })
}

// Settle the queue head: after resolve, if items remain queued, the head rendered by FeedbackHost automatically advances to the next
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
