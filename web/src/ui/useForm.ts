// Form-validation composable (P1-4 §A3): declarative rules replace per-page hand-rolled code.
// - submit buttons are never disabled for "not filled in": validate on click and focus the first invalid field (submit-on-demand);
// - liveness: fields with a shown error re-validate on input (the error clears as soon as it is gone); untouched fields show no errors;
// - focus the first invalid field: invalid fields carry input-error/select-error/textarea-error
//   classes per the visual contract (AppModal lives inside dialog[open]); the DOM is located from that, so pages need no per-field refs;
// - run(fn): errors mean fn is not called; otherwise submitting=true → await fn → finally reset
//   (fn does its own try/catch toast; server-side field errors can be written back into errors).
import { nextTick, reactive, ref, watch } from 'vue'

export interface FormRule {
  type: 'required' | 'pattern' | 'min' | 'max' | 'custom'
  msg: string
  value?: RegExp | number
  check?: (v: any, form: any) => boolean
}

export function useForm<T extends Record<string, any>>(
  rules: { [K in keyof T]?: FormRule[] },
  initial: T,
) {
  const form = reactive<T>({ ...initial })
  const errors = reactive<Record<string, string>>({})
  const submitting = ref(false)
  const initialSnapshot: T = { ...initial }

  function validateField(key: string): boolean {
    const rs = (rules as Record<string, FormRule[]>)[key]
    if (!rs || !rs.length) {
      delete errors[key]
      return true
    }
    const v = (form as any)[key]
    for (const r of rs) {
      let ok = true
      if (r.type === 'required') {
        ok = v !== undefined && v !== null && String(v).trim() !== ''
      } else if (r.type === 'pattern') {
        ok = r.value instanceof RegExp ? r.value.test(String(v ?? '')) : true
      } else if (r.type === 'min') {
        ok = v === '' || v === null || v === undefined || Number(v) >= (r.value as number)
      } else if (r.type === 'max') {
        ok = v === '' || v === null || v === undefined || Number(v) <= (r.value as number)
      } else if (r.type === 'custom') {
        ok = r.check ? !!r.check(v, form) : true
      }
      if (!ok) {
        errors[key] = r.msg
        return false
      }
    }
    delete errors[key]
    return true
  }

  function focusFirstError() {
    if (typeof document === 'undefined') return
    const el = document.querySelector<HTMLElement>(
      'dialog[open] .input-error, dialog[open] .select-error, dialog[open] .textarea-error',
    )
    el?.focus()
  }

  async function run(fn: () => Promise<unknown> | unknown): Promise<boolean> {
    if (submitting.value) return false
    let firstBad: string | null = null
    for (const key of Object.keys(rules)) {
      if (!validateField(key) && !firstBad) firstBad = key
    }
    if (firstBad) {
      await nextTick()
      focusFirstError()
      return false
    }
    submitting.value = true
    try {
      await fn()
    } finally {
      submitting.value = false
    }
    return true
  }

  function reset(next?: Partial<T>) {
    Object.keys(initialSnapshot).forEach((k) => {
      ;(form as any)[k] = (initialSnapshot as any)[k]
    })
    if (next) Object.assign(form, next)
    Object.keys(errors).forEach((k) => delete errors[k])
  }

  // Fields with a shown error re-validate on input (the error clears once gone); untouched fields show no errors
  for (const key of Object.keys(rules)) {
    watch(
      () => (form as any)[key],
      () => {
        if (errors[key]) validateField(key)
      },
    )
  }

  return { form, errors, submitting, run, reset, validateField }
}
