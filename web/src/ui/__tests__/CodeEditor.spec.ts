// @vitest-environment jsdom
// CodeEditor.spec.ts — the shared Monaco editor. The engine chunk NEVER loads in jsdom; loadMonaco
// is mocked with the editor surface the component touches. Pins: lazy load, readOnly/language
// options, v-model in both directions (no echo loop), theme flip, dispose, load-failure fallback.
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'

const h = vi.hoisted(() => {
  const modelDispose = vi.fn()
  const editorDispose = vi.fn()
  const updateOptions = vi.fn()
  const layout = vi.fn()
  const setModelLanguage = vi.fn()
  const revealLineInCenter = vi.fn()
  const setPosition = vi.fn()
  const decoSet = vi.fn()
  const decoClear = vi.fn()
  const createDecorationsCollection = vi.fn(() => ({ set: decoSet, clear: decoClear }))
  let changeHandler: (() => void) | null = null
  let currentValue = 'initial'
  const setValue = vi.fn((v: string) => { currentValue = v })
  const model = {
    getValue: vi.fn(() => currentValue),
    setValue,
    getLineCount: vi.fn(() => 500),
    onDidChangeContent: vi.fn((cb: () => void) => { changeHandler = cb; return { dispose: vi.fn() } }),
    dispose: modelDispose,
  }
  const create = vi.fn((_host: unknown, _opts: unknown) => ({
    getModel: () => model, updateOptions, layout, dispose: editorDispose,
    revealLineInCenter, setPosition, createDecorationsCollection,
  }))
  const loadMonaco = vi.fn(async () => ({ editor: { create, setModelLanguage } }))
  return {
    model, create, loadMonaco, modelDispose, editorDispose, updateOptions, layout, setModelLanguage, setValue,
    revealLineInCenter, setPosition, decoSet, decoClear, createDecorationsCollection,
    setCurrentValue: (v: string) => { currentValue = v },
    fireChange: () => changeHandler?.(),
    reset: () => { changeHandler = null; currentValue = 'initial' },
  }
})

vi.mock('../monaco', () => ({ loadMonaco: () => h.loadMonaco() }))
vi.mock('../monacoLang', () => ({
  monacoThemeNow: vi.fn(() => 'vs'),
  monacoLangOf: vi.fn(() => 'sql'),
}))

import CodeEditor from '../CodeEditor.vue'

beforeEach(() => {
  vi.clearAllMocks()
  h.reset()
  document.documentElement.setAttribute('data-theme', 'sentia-light')
  // jsdom has no ResizeObserver; the component guards on typeof.
  ;(globalThis as any).ResizeObserver = undefined
})

afterEach(() => {
  document.documentElement.removeAttribute('data-theme')
})

async function ready(props: Record<string, unknown> = {}) {
  const w = mount(CodeEditor, { props: { modelValue: 'initial', ...props } })
  await flushPromises()
  await new Promise((r) => requestAnimationFrame(r))
  return w
}

describe('CodeEditor (mocked engine)', () => {
  it('loads Monaco lazily and passes readOnly + language', async () => {
    const w = await ready({ language: 'sql', readOnly: true })
    expect(h.loadMonaco).toHaveBeenCalledTimes(1)
    const opts = h.create.mock.calls[0][1] as Record<string, unknown>
    expect(opts.readOnly).toBe(true)
    expect(opts.language).toBe('sql')
    expect(opts.value).toBe('initial')
    expect(w.find('[data-testid="code-editor"]').exists()).toBe(true)
    w.unmount()
  })

  it('fixed height lives on the flex root, not the flex-1 host', async () => {
    const w = await ready({ height: '20rem' })
    // flex-1 (flex-basis:0) on an auto-height parent otherwise overrides the
    // inline height and min-h-0 lets the editor collapse to a flat strip.
    const host = w.find('[data-testid="code-editor"]').element as HTMLElement
    expect((host.parentElement as HTMLElement).style.height).toBe('20rem')
    expect(host.style.height).toBe('')
    w.unmount()
  })

  it('fill mode drops the inline height and fills its parent instead', async () => {
    const w = await ready({ fill: true })
    const host = w.find('[data-testid="code-editor"]').element as HTMLElement
    const root = host.parentElement as HTMLElement
    expect(root.style.height).toBe('')
    expect(root.className).toContain('h-full')
    w.unmount()
  })

  it('emits update:modelValue on user edits', async () => {
    const w = await ready()
    h.setCurrentValue('CREATE TABLE t (id INT);')
    h.fireChange()
    expect(w.emitted('update:modelValue')).toEqual([['CREATE TABLE t (id INT);']])
    w.unmount()
  })

  it('external value change pushes setValue without an echo emit', async () => {
    const w = await ready()
    await w.setProps({ modelValue: 'SELECT 1;' })
    expect(h.setValue).toHaveBeenCalledWith('SELECT 1;')
    expect(w.emitted('update:modelValue')).toBeUndefined()
    w.unmount()
  })

  it('language/readOnly flips update the live editor', async () => {
    const w = await ready({ language: 'sql' })
    await w.setProps({ language: 'json', readOnly: true })
    expect(h.setModelLanguage).toHaveBeenCalledWith(h.model, 'json')
    expect(h.updateOptions).toHaveBeenCalledWith(expect.objectContaining({ readOnly: true }))
    w.unmount()
  })

  it('theme flip updates options; unmount disposes model + editor', async () => {
    const w = await ready()
    document.documentElement.setAttribute('data-theme', 'sentia-dark')
    await new Promise((r) => setTimeout(r, 20))
    expect(h.updateOptions).toHaveBeenCalledWith(expect.objectContaining({ theme: 'vs' }))
    w.unmount()
    expect(h.modelDispose).toHaveBeenCalled()
    expect(h.editorDispose).toHaveBeenCalled()
  })

  it('reveals and decorates a code-jump target line', async () => {
    const w = await ready({ revealLine: 125, readOnly: true })
    expect(h.revealLineInCenter).toHaveBeenCalledWith(125)
    expect(h.setPosition).toHaveBeenCalledWith({ lineNumber: 125, column: 1 })
    expect(h.decoSet).toHaveBeenCalledWith([expect.objectContaining({
      range: { startLineNumber: 125, startColumn: 1, endLineNumber: 125, endColumn: 1 },
      options: { isWholeLine: true, className: 'code-jump-line' },
    })])
    w.unmount()
  })

  it('clears the highlight when the target line is removed', async () => {
    const w = await ready({ revealLine: 125 })
    await w.setProps({ revealLine: 0 })
    expect(h.decoClear).toHaveBeenCalled()
    w.unmount()
  })

  it('load failure emits error and shows a plain-text fallback', async () => {
    h.loadMonaco.mockRejectedValueOnce(new Error('chunk failed'))
    const w = mount(CodeEditor, { props: { modelValue: 'fallback text' } })
    await flushPromises()
    expect(w.emitted('error')).toHaveLength(1)
    expect(w.find('pre').text()).toBe('fallback text')
    expect(h.create).not.toHaveBeenCalled()
    w.unmount()
  })
})
