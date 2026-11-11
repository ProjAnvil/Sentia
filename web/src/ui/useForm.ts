// 表单校验 composable（P1-4 §A3）：声明式规则替代逐页手写。
// - 不因「未填」禁用提交按钮：允许点击后校验并聚焦第一个错误字段（submit-on-demand）；
// - 实时性：已出错的字段在 input 时重校验（错消即清）；未触碰字段不显示错误；
// - 聚焦第一个错误字段：错误字段按视觉契约带 input-error/select-error/textarea-error
//   类（AppModal 处于 dialog[open] 内），据此定位 DOM，页面无需逐字段注册 ref；
// - run(fn)：有错不调 fn；无错 submitting=true → await fn → finally 复位
//   （fn 自行 try/catch toast，服务器字段错误可写回 errors）。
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

  // 已出错字段随输入重校验（错消即清）；未触碰字段不显示错误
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
