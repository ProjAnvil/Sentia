// @vitest-environment jsdom
// MonacoView.spec.ts — the immersive workbench viewer (2026-11-22). The Monaco chunk
// itself must NEVER load in jsdom; the loader singleton is mocked with a fake monaco
// exposing the editor surface the component touches. Pins:
//   - diff mode: createDiffEditor with read-only options + original/modified models;
//   - code mode: single model, setValue on content change (model reused, not rebuilt);
//   - dispose on unmount (models + editors + observer);
//   - theme follows daisyUI data-theme flips on <html>.
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'

const diffDispose = vi.fn()
const editorDispose = vi.fn()
const modelDispose = vi.fn()
const diffUpdate = vi.fn()
const createDiffEditor = vi.fn(() => ({ setModel: vi.fn(), dispose: diffDispose, updateOptions: diffUpdate }))
const create = vi.fn(() => ({ setModel: vi.fn(), dispose: editorDispose, updateOptions: vi.fn() }))
const createModel = vi.fn(() => ({ setValue: vi.fn(), dispose: modelDispose }))

vi.mock('../monaco', () => ({
  loadMonaco: vi.fn(async () => ({
    editor: { createDiffEditor, create, createModel },
  })),
}))
vi.mock('../monacoLang', () => ({
  monacoThemeNow: vi.fn(() => 'vs-dark'),
  monacoLangOf: vi.fn((p: string) => (p.endsWith('.go') ? 'go' : 'plaintext')),
}))

import MonacoView from '../MonacoView.vue'
import { loadMonaco } from '../monaco'

beforeEach(() => {
  vi.clearAllMocks()
  document.documentElement.setAttribute('data-theme', 'sentia-dark')
})

afterEach(() => {
  document.documentElement.removeAttribute('data-theme')
})

describe('MonacoView (mocked engine)', () => {
  it('diff mode: creates a read-only diff editor with original/modified models', async () => {
    const w = mount(MonacoView, { props: { mode: 'diff', old: 'a\n', new: 'b\n', language: 'go' } })
    await flushPromises()
    await new Promise((r) => requestAnimationFrame(r))
    expect(loadMonaco).toHaveBeenCalled()
    expect(createDiffEditor).toHaveBeenCalledTimes(1)
    const opts = (createDiffEditor as unknown as { mock: { calls: unknown[][] } }).mock.calls[0][1] as Record<string, unknown>
    expect(opts.readOnly).toBe(true)
    expect(opts.renderSideBySide).toBe(true)
    // two content models (original + modified) + setModel wired
    expect(createModel).toHaveBeenCalledTimes(2)
    w.unmount()
  })

  it('code mode: one model; content change reuses it via setValue', async () => {
    const w = mount(MonacoView, { props: { mode: 'code', value: 'x\n', language: 'plaintext' } })
    await flushPromises()
    await new Promise((r) => requestAnimationFrame(r))
    expect(create).toHaveBeenCalledTimes(1)
    expect(createModel).toHaveBeenCalledTimes(1)
    const model0 = createModel.mock.results[0].value
    await w.setProps({ value: 'y\n' })
    expect(model0.setValue).toHaveBeenCalledWith('y\n')
    expect(createModel).toHaveBeenCalledTimes(1) // model reused, not rebuilt
    w.unmount()
  })

  it('unmount disposes editors and models; theme flips update options', async () => {
    const w = mount(MonacoView, { props: { mode: 'diff', old: 'a', new: 'b', language: 'go' } })
    await flushPromises()
    await new Promise((r) => requestAnimationFrame(r))
    document.documentElement.setAttribute('data-theme', 'sentia-light')
    await new Promise((r) => setTimeout(r, 20))
    expect(diffUpdate).toHaveBeenCalled()
    w.unmount()
    expect(diffDispose).toHaveBeenCalled()
    expect(modelDispose).toHaveBeenCalled()
  })
})
