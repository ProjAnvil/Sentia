// @vitest-environment jsdom
// useForm validation semantics (incl. min/max skip-empty) + run()/focus DOM behavior (task 6).
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { nextTick } from 'vue'
import { useForm, type FormRule } from '../useForm'

beforeEach(() => {
  document.body.innerHTML = ''
})

describe('rule evaluation', () => {
  it('required rejects empty/whitespace/null/undefined, accepts real values', () => {
    const rules = { name: [{ type: 'required', msg: '必填' }] as FormRule[] }
    const f = useForm(rules, { name: '' })
    expect(f.validateField('name')).toBe(false)
    expect(f.errors.name).toBe('必填')
    f.form.name = '   '
    expect(f.validateField('name')).toBe(false)
    f.form.name = null as unknown as string
    expect(f.validateField('name')).toBe(false)
    f.form.name = 'ok'
    expect(f.validateField('name')).toBe(true)
    expect(f.errors.name).toBeUndefined()
  })

  it('pattern tests String(value) — including empty string', () => {
    const f = useForm(
      { code: [{ type: 'pattern', msg: '格式错', value: /^\d+$/ }] },
      { code: 'abc' },
    )
    expect(f.validateField('code')).toBe(false)
    f.form.code = '123'
    expect(f.validateField('code')).toBe(true)
    f.form.code = '' // empty string is tested against the pattern (no skip)
    expect(f.validateField('code')).toBe(false)
  })

  it('min skips empty input but enforces numeric values (min-skip-empty semantics)', () => {
    const f = useForm({ budget: [{ type: 'min', msg: '至少 1', value: 1 }] }, { budget: '' })
    expect(f.validateField('budget')).toBe(true) // '' skipped
    f.form.budget = null as unknown as string
    expect(f.validateField('budget')).toBe(true) // null skipped
    f.form.budget = undefined as unknown as string
    expect(f.validateField('budget')).toBe(true) // undefined skipped
    f.form.budget = '0'
    expect(f.validateField('budget')).toBe(false) // numeric 0 < 1
    expect(f.errors.budget).toBe('至少 1')
    f.form.budget = '2'
    expect(f.validateField('budget')).toBe(true)
    f.form.budget = 0 as unknown as string
    expect(f.validateField('budget')).toBe(false)
  })

  it('max mirrors min (skip empty, enforce upper bound)', () => {
    const f = useForm({ n: [{ type: 'max', msg: '最多 10', value: 10 }] }, { n: '' })
    expect(f.validateField('n')).toBe(true)
    f.form.n = '11'
    expect(f.validateField('n')).toBe(false)
    f.form.n = '10'
    expect(f.validateField('n')).toBe(true)
  })

  it('custom rules receive (value, form) and can cross-reference fields (no empty skip)', () => {
    const check = vi.fn((v: string, form: { min: string; max: string }) => Number(v) >= Number(form.min))
    const f = useForm(
      { max: [{ type: 'custom', msg: '须 ≥ min', check }] },
      { min: '5', max: '3' },
    )
    expect(f.validateField('max')).toBe(false) // 3 < 5
    expect(f.errors.max).toBe('须 ≥ min')
    expect(check).toHaveBeenCalledWith('3', f.form)
    f.form.max = '7'
    expect(f.validateField('max')).toBe(true)
    expect(check).toHaveBeenLastCalledWith('7', f.form)
  })

  it('multiple rules fail on the first violated one', () => {
    const f = useForm(
      {
        name: [
          { type: 'required', msg: '必填' },
          { type: 'pattern', msg: '字母', value: /^[a-z]+$/ },
        ],
      },
      { name: '' },
    )
    expect(f.validateField('name')).toBe(false)
    expect(f.errors.name).toBe('必填')
    f.form.name = '123'
    expect(f.validateField('name')).toBe(false)
    expect(f.errors.name).toBe('字母')
  })

  it('fields without rules always validate clean', () => {
    const f = useForm({}, { anything: '' })
    expect(f.validateField('anything')).toBe(true)
    expect(f.errors.anything).toBeUndefined()
  })
})

describe('live re-validation', () => {
  it('a shown error clears as soon as the input becomes valid', async () => {
    const f = useForm({ name: [{ type: 'required', msg: '必填' }] }, { name: '' })
    f.validateField('name')
    expect(f.errors.name).toBe('必填')
    f.form.name = 'ok'
    await nextTick()
    expect(f.errors.name).toBeUndefined()
  })

  it('untouched fields never gain errors from unrelated edits', async () => {
    const f = useForm(
      {
        a: [{ type: 'required', msg: 'A 必填' }],
        b: [{ type: 'required', msg: 'B 必填' }],
      },
      { a: 'x', b: 'y' },
    )
    f.form.a = ''
    await nextTick()
    expect(f.errors.a).toBeUndefined() // no error until validated
    expect(f.errors.b).toBeUndefined()
  })

  it('a valid-but-errored-elsewhere field does not revalidate silently', async () => {
    const f = useForm(
      {
        a: [{ type: 'required', msg: 'A 必填' }],
        b: [{ type: 'required', msg: 'B 必填' }],
      },
      { a: 'x', b: 'y' },
    )
    f.validateField('a')
    expect(f.errors.a).toBeUndefined()
    f.form.b = '' // b's watcher only fires when errors.b exists
    await nextTick()
    expect(f.errors.b).toBeUndefined()
  })
})

describe('run()', () => {
  function mountDialogWithBadInput() {
    const dialog = document.createElement('dialog')
    dialog.setAttribute('open', '')
    const bad = document.createElement('input')
    bad.className = 'input-error'
    dialog.appendChild(bad)
    document.body.appendChild(dialog)
    return bad
  }

  it('does not call fn when a rule fails and focuses the first invalid field', async () => {
    const bad = mountDialogWithBadInput()
    const fn = vi.fn()
    const f = useForm(
      { name: [{ type: 'required', msg: '必填' }] },
      { name: '' },
    )
    const ok = await f.run(fn)
    expect(ok).toBe(false)
    expect(fn).not.toHaveBeenCalled()
    expect(f.errors.name).toBe('必填')
    expect(document.activeElement).toBe(bad)
  })

  it('calls fn with submitting true inside and reset after; returns true', async () => {
    const seen: boolean[] = []
    const fn = vi.fn(async () => {
      seen.push(f.submitting.value)
    })
    const f = useForm({ name: [{ type: 'required', msg: '必填' }] }, { name: 'ok' })
    const ok = await f.run(fn)
    expect(ok).toBe(true)
    expect(fn).toHaveBeenCalledOnce()
    expect(seen).toEqual([true])
    expect(f.submitting.value).toBe(false)
  })

  it('resets submitting even when fn throws (error propagates)', async () => {
    const f = useForm({ name: [] }, { name: 'x' })
    await expect(
      f.run(() => {
        throw new Error('boom')
      }),
    ).rejects.toThrow('boom')
    expect(f.submitting.value).toBe(false)
  })

  it('re-entrant run while submitting is rejected as false', async () => {
    const f = useForm({ name: [] }, { name: 'x' })
    let release!: () => void
    const gate = new Promise<void>((r) => (release = r))
    const first = f.run(() => gate)
    expect(await f.run(() => {})).toBe(false) // still submitting
    release()
    expect(await first).toBe(true)
  })
})

describe('reset()', () => {
  it('restores the initial snapshot and clears errors', () => {
    const f = useForm({ name: [{ type: 'required', msg: '必填' }] }, { name: 'init' })
    f.form.name = 'changed'
    f.validateField('name')
    f.form.name = ''
    f.validateField('name')
    expect(f.errors.name).toBe('必填')
    f.reset()
    expect(f.form.name).toBe('init')
    expect(Object.keys(f.errors)).toHaveLength(0)
  })

  it('applies a partial override on top of the snapshot', () => {
    const f = useForm({ a: '1', b: '2' }, { a: '1', b: '2' })
    f.form.a = 'x'
    f.reset({ b: '9' })
    expect(f.form.a).toBe('1')
    expect(f.form.b).toBe('9')
  })
})
