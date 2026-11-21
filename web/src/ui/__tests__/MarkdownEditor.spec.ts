// @vitest-environment jsdom
// MarkdownEditor.spec.ts (ruling #4, 2026-11-20): the Vditor wrapper — lazy module load
// on mount, option wiring (mode wysiwyg / self-hosted cdn / locale lang / cache off / lean
// toolbar without emoji), the two-way modelValue contract (input emits upward; external
// prop changes push setValue; the echo guard keeps a programmatic setValue from
// re-emitting), the exposed focus/getValue, and destroy-on-unmount. The vditor module
// is stubbed with a capturing mock class; the CSS side-effect import is mocked empty.
//
// Docs-assets (2026-11-20): docType/docId gates the upload wiring (Vditor upload option
// + toolbar button only with a doc identity), the multipart handler inserts RELATIVE
// refs, the host paste interception converts bare online-image URLs through the JSON
// ingest path (falling back to the raw text on rejection), and the MutationObserver
// hydrates img[src^="assets/"] from authed blobs with revoke-on-unmount.
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../i18n/zh-CN'
import en from '../../i18n/en-US'

const instances = vi.hoisted(() => [] as any[])
vi.mock('vditor', () => ({
  default: vi.fn().mockImplementation((el: HTMLElement, options: Record<string, any>) => {
    const inst = {
      el,
      options,
      value: options?.value ?? '',
      setValue: vi.fn(function (this: any, v: string) { this.value = v }),
      getValue: vi.fn(function (this: any) { return this.value }),
      insertValue: vi.fn(),
      focus: vi.fn(),
      destroy: vi.fn(),
    }
    instances.push(inst)
    return inst
  }),
}))
vi.mock('vditor/dist/index.css', () => ({}))
vi.mock('../../api/http', () => ({
  api: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.message || e?.message || 'api error'),
}))
vi.mock('../feedback', () => ({ toast: vi.fn() }))

import { api } from '../../api/http'
import { toast } from '../feedback'
import MarkdownEditor from '../MarkdownEditor.vue'

const i18nZh = createI18n({ legacy: false, locale: 'zh-CN', messages: { 'zh-CN': zh } })
const i18nEn = createI18n({ legacy: false, locale: 'en-US', messages: { 'en-US': en } })

beforeEach(() => {
  vi.clearAllMocks()
  instances.length = 0
  URL.createObjectURL = vi.fn(() => 'blob:mock')
  URL.revokeObjectURL = vi.fn()
  ;(api.get as any).mockResolvedValue({ data: new Blob(['x'], { type: 'image/png' }) })
  ;(api.post as any).mockResolvedValue({ data: [] })
})

function mountEditor(modelValue = '# hi', locale: 'zh' | 'en' = 'zh', extraProps: Record<string, unknown> = {}, attach = false) {
  return mount(MarkdownEditor, {
    props: { modelValue, ...extraProps },
    // the img-hydration path checks node connectivity — those tests attach to the document
    attachTo: attach ? document.body : undefined,
    global: { plugins: [locale === 'zh' ? i18nZh : i18nEn] },
  })
}

describe('MarkdownEditor — lazy instantiation', () => {
  it('constructs Vditor on mount with the ruling options: wysiwyg mode, self-hosted cdn, cache off, locale lang, lean toolbar', async () => {
    const w = mountEditor('# 草稿')
    await flushPromises()
    expect(instances).toHaveLength(1)
    const { options } = instances[0]
    expect(options.mode).toBe('wysiwyg')
    expect(options.cdn).toBe('/vditor')
    expect(options.cache).toEqual({ enable: false })
    expect(options.lang).toBe('zh_CN')
    expect(options.value).toBe('# 草稿')
    expect(options.minHeight).toBe(260)
    // lean toolbar: no emoji, the core marks + history/view controls present
    expect(options.toolbar).not.toContain('emoji')
    for (const item of ['bold', 'italic', 'strike', 'list', 'ordered-list', 'check', 'quote', 'line', 'code', 'inline-code', 'link', 'table', 'undo', 'redo', 'fullscreen', 'edit-mode']) {
      expect(options.toolbar).toContain(item)
    }
    // headings 1-3 ride as custom prefix items
    expect(options.toolbar.filter((i: any) => typeof i === 'object').map((i: any) => i.name)).toEqual(['heading-1', 'heading-2', 'heading-3'])
    // attached to the host element carrying the min-height style
    expect(instances[0].el).toBe(w.find('.markdown-editor').element)
  })

  it('lang follows the app locale (en_US when not zh-CN)', async () => {
    mountEditor('', 'en')
    await flushPromises()
    expect(instances[0].options.lang).toBe('en_US')
  })
})

describe('MarkdownEditor — modelValue contract', () => {
  it('input events emit update:modelValue', async () => {
    const w = mountEditor('# a')
    await flushPromises()
    instances[0].options.input('# a edited')
    expect(w.emitted('update:modelValue')![0]).toEqual(['# a edited'])
  })

  it('echo guard: input firing with the prop value (programmatic setValue) does not re-emit', async () => {
    const w = mountEditor('# a')
    await flushPromises()
    instances[0].options.input('# a')
    expect(w.emitted('update:modelValue')).toBeUndefined()
  })

  it('external modelValue changes push setValue; no-op when the value already matches', async () => {
    const w = mountEditor('# a')
    await flushPromises()
    await w.setProps({ modelValue: '# external' })
    expect(instances[0].setValue).toHaveBeenCalledWith('# external')
    instances[0].value = '# external'
    await w.setProps({ modelValue: '# external' })
    expect(instances[0].setValue).toHaveBeenCalledTimes(1)
  })
})

describe('MarkdownEditor — lifecycle + exposed API', () => {
  it('exposes focus() and getValue(); unmount destroys the instance', async () => {
    const w = mountEditor('# draft')
    await flushPromises()
    w.vm.focus()
    expect(instances[0].focus).toHaveBeenCalled()
    expect(w.vm.getValue()).toBe('# draft')

    w.unmount()
    expect(instances[0].destroy).toHaveBeenCalledTimes(1)
  })

  it('unmounting while the vditor chunk is still loading never constructs (guard)', async () => {
    const w = mountEditor('# x')
    w.unmount()
    await flushPromises()
    expect(instances).toHaveLength(0)
  })
})

// ---------- docs-assets: upload wiring gated on docType+docId ----------

describe('MarkdownEditor — document asset wiring', () => {
  it('with docType+docId: upload option rides along and the toolbar gains the upload button', async () => {
    mountEditor('# a', 'zh', { docType: 'spec', docId: 11 })
    await flushPromises()
    const { options } = instances[0]
    expect(options.upload).toMatchObject({ accept: 'image/*', multiple: true })
    expect(typeof options.upload.handler).toBe('function')
    expect(options.toolbar).toContain('upload')
  })

  it('without a doc identity (or docId 0): no upload option, no upload toolbar item (templates/KB/release keep the plain editor)', async () => {
    mountEditor('# a')
    await flushPromises()
    expect(instances[0].options.upload).toBeUndefined()
    expect(instances[0].options.toolbar).not.toContain('upload')

    mountEditor('# b', 'zh', { docType: 'plan', docId: 0 })
    await flushPromises()
    expect(instances[1].options.upload).toBeUndefined()
    expect(instances[1].options.toolbar).not.toContain('upload')
  })

  it('upload handler posts multipart files[0..n] and inserts the RELATIVE refs; null return', async () => {
    ;(api.post as any).mockResolvedValue({
      data: [{ name: 'a.png', ref: 'assets/a.png', url: '/api/docs/spec/11/assets/a.png' }],
    })
    mountEditor('# a', 'zh', { docType: 'spec', docId: 11 })
    await flushPromises()
    const file = new File(['x'], 'a.png', { type: 'image/png' })
    const ret = await instances[0].options.upload.handler([file])
    expect(ret).toBeNull()
    expect(api.post).toHaveBeenCalledTimes(1)
    const [url, form, cfg] = (api.post as any).mock.calls[0]
    expect(url).toBe('/docs/spec/11/assets')
    expect(form).toBeInstanceOf(FormData)
    expect(form.get('files[0]')).toBe(file)
    expect(cfg.headers['Content-Type']).toBe('multipart/form-data')
    expect(instances[0].insertValue).toHaveBeenCalledWith('![](assets/a.png)\n')
  })

  it('with assetCtx (item forms, no doc identity): the toolbar gains upload and the handler posts /md-assets carrying the ctx field', async () => {
    ;(api.post as any).mockResolvedValue({
      data: [{ name: 'm.png', ref: 'assets/m.png', url: '/api/md-files/m.png' }],
    })
    mountEditor('', 'zh', { assetCtx: 'defect' })
    await flushPromises()
    const { options } = instances[0]
    // toolbar always renders; the upload (image) button is part of it whenever upload wiring exists
    expect(options.toolbar).toContain('upload')
    expect(options.upload).toMatchObject({ accept: 'image/*', multiple: true })
    const ret = await options.upload.handler([new File(['x'], 'm.png', { type: 'image/png' })])
    expect(ret).toBeNull()
    const [url, form] = (api.post as any).mock.calls[0]
    expect(url).toBe('/md-assets')
    expect(form).toBeInstanceOf(FormData)
    expect(form.get('ctx')).toBe('defect')
    expect(form.get('files[0]')).toBeInstanceOf(File)
    expect(instances[0].insertValue).toHaveBeenCalledWith('![](assets/m.png)\n')
  })

  it('upload failure: one toast with md.uploadFailed + the backend message as Vditor error tip', async () => {
    ;(api.post as any).mockRejectedValue({ response: { data: { message: 'image exceeds the 10MB limit' } } })
    mountEditor('# a', 'zh', { docType: 'plan', docId: 7 })
    await flushPromises()
    const ret = await instances[0].options.upload.handler([new File(['x'], 'big.png', { type: 'image/png' })])
    expect(toast).toHaveBeenCalledWith('图片上传失败', 'error')
    expect(ret).toBe('image exceeds the 10MB limit')
    expect(instances[0].insertValue).not.toHaveBeenCalled()
  })

  // jsdom ships no ClipboardEvent/DataTransfer constructors — a plain cancelable Event
  // with a stubbed clipboardData exercises the listener contract.
  function pasteEvent(text: string, files: unknown[] = []): Event {
    const ev = new Event('paste', { bubbles: true, cancelable: true })
    Object.defineProperty(ev, 'clipboardData', {
      value: { getData: (type: string) => (type === 'text/plain' ? text : ''), files },
    })
    return ev
  }

  it('bare online-image URL paste: intercepted (default prevented), POSTed as {urls}, ref inserted', async () => {
    ;(api.post as any).mockResolvedValue({
      data: [{ name: 'x.jpg', ref: 'assets/x.jpg', url: '/api/docs/spec/11/assets/x.jpg' }],
    })
    const w = mountEditor('# a', 'zh', { docType: 'spec', docId: 11 })
    await flushPromises()
    const host = w.find('.markdown-editor').element
    host.dispatchEvent(pasteEvent('https://cdn.example.com/pic.jpg'))
    await flushPromises()
    expect(api.post).toHaveBeenCalledWith('/docs/spec/11/assets', { urls: ['https://cdn.example.com/pic.jpg'] }, { _silent: true })
    expect(instances[0].insertValue).toHaveBeenCalledWith('![](assets/x.jpg)\n')
  })

  it('URL query/hash tails match; non-image text and file pastes stay untouched', async () => {
    const w = mountEditor('# a', 'zh', { docType: 'spec', docId: 11 })
    await flushPromises()
    const host = w.find('.markdown-editor').element
    // extension + query string still counts as a bare image URL
    host.dispatchEvent(pasteEvent('https://a.b/c.png?w=100#x'))
    await flushPromises()
    expect(api.post).toHaveBeenCalledTimes(1)
    // plain prose → no interception, no api call
    host.dispatchEvent(pasteEvent('https://a.b/report.pdf'))
    host.dispatchEvent(pasteEvent('just some words'))
    // local image FILES route through Vditor's own upload pipeline, not the host hook
    host.dispatchEvent(pasteEvent('https://a.b/c.png', [new File(['x'], 'c.png', { type: 'image/png' })]))
    await flushPromises()
    expect(api.post).toHaveBeenCalledTimes(1)
    // and no doc identity → never intercepts
    const w2 = mountEditor('# b')
    await flushPromises()
    ;(w2.find('.markdown-editor').element as HTMLElement).dispatchEvent(pasteEvent('https://a.b/c.png'))
    await flushPromises()
    expect(api.post).toHaveBeenCalledTimes(1)
  })

  it('ingest rejection: warning toast + the original URL lands as plain text', async () => {
    ;(api.post as any).mockRejectedValue({ response: { data: { message: 'refusing to fetch a private address' } } })
    const w = mountEditor('# a', 'zh', { docType: 'spec', docId: 11 })
    await flushPromises()
    w.find('.markdown-editor').element.dispatchEvent(pasteEvent('http://10.0.0.1/x.png'))
    await flushPromises()
    expect(toast).toHaveBeenCalledWith('在线图片导入失败，已粘贴原链接', 'warning')
    expect(instances[0].insertValue).toHaveBeenCalledWith('http://10.0.0.1/x.png')
  })

  it('renders relative-asset imgs through authed blob fetches; object URLs revoked on unmount', async () => {
    const w = mountEditor('# a', 'zh', { docType: 'spec', docId: 11 }, true)
    await flushPromises()
    const host = instances[0].el as HTMLElement
    const img = document.createElement('img')
    img.setAttribute('src', 'assets/pic.png')
    host.appendChild(img)
    await flushPromises()
    await flushPromises() // observer microtask → fetch → apply
    expect(api.get).toHaveBeenCalledWith('/docs/spec/11/assets/pic.png', { responseType: 'blob', _silent: true })
    expect(img.getAttribute('data-asset')).toBe('/docs/spec/11/assets/pic.png')
    expect(img.src).toBe('blob:mock')
    // absolute-URL imgs are never touched
    const ext = document.createElement('img')
    ext.setAttribute('src', 'https://a.b/x.png')
    host.appendChild(ext)
    await flushPromises()
    expect(ext.getAttribute('data-asset')).toBeNull()
    expect(URL.revokeObjectURL).not.toHaveBeenCalled()

    // unmount: the blob lifecycle ends with the editor
    w.unmount()
    expect(instances[0].destroy).toHaveBeenCalled()
    expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:mock')
  })

  it('a doc-identity swap drops the hydrated blobs of the previous document', async () => {
    const w = mountEditor('# a', 'zh', { docType: 'spec', docId: 11 }, true)
    await flushPromises()
    const host = instances[0].el as HTMLElement
    const img = document.createElement('img')
    img.setAttribute('src', 'assets/pic.png')
    host.appendChild(img)
    await flushPromises()
    await flushPromises()
    expect(img.src).toBe('blob:mock')

    await w.setProps({ docId: 12 }) // same editor, next document
    await flushPromises()
    await flushPromises()
    expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:mock') // old doc's blobs dropped
    expect(api.get).toHaveBeenCalledWith('/docs/spec/12/assets/pic.png', { responseType: 'blob', _silent: true })
  })
})
