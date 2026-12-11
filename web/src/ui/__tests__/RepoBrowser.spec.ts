// @vitest-environment jsdom
// RepoBrowser.spec.ts — code-jump deep link: auto-open the file, expand its
// directories, and hand the target line to the read-only editor.
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../i18n/zh-CN'
import RepoBrowser from '../RepoBrowser.vue'

const h = vi.hoisted(() => ({ get: vi.fn() }))
vi.mock('../../api/http', () => ({
  api: { get: (...args: unknown[]) => h.get(...args) },
  errMsg: vi.fn((e: any) => e?.message || 'error'),
}))
vi.mock('../CodeEditor.vue', () => ({
  __esModule: true,
  default: {
    name: 'CodeEditor',
    props: ['modelValue', 'language', 'readOnly', 'minimap', 'fill', 'revealLine'],
    template: '<div data-testid="code-editor-stub" :data-reveal-line="revealLine"></div>',
  },
}))
vi.mock('../CodeViewer.vue', () => ({ __esModule: true, default: { template: '<div></div>' } }))
vi.mock('../FileIcon.vue', () => ({ __esModule: true, default: { props: ['path', 'dir', 'open', 'size'], template: '<span></span>' } }))

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

const fileRow = { path: 'internal/agent/woca.go', content: 'line1\nline2', language: 'go', truncated: false, total_lines: 2 }

beforeEach(() => {
  vi.clearAllMocks()
  h.get.mockImplementation((url: string, config?: { params?: { path?: string } }) => {
    if (url.endsWith('/files')) {
      return Promise.resolve({ data: [{ path: 'internal/agent/woca.go', size: 12 }, { path: 'README.md', size: 3 }] })
    }
    if (url.endsWith('/file')) {
      return Promise.resolve({ data: { ...fileRow, path: config?.params?.path || fileRow.path } })
    }
    return Promise.resolve({ data: [] })
  })
})

function render(props: Record<string, unknown> = {}) {
  return mount(RepoBrowser, {
    props: { open: true, inline: true, repoId: 1, ...props },
    global: { plugins: [i18n] },
  })
}

describe('RepoBrowser code-jump deep link', () => {
  it('opens the target file, expands ancestors and reveals the line', async () => {
    const w = await render({ initialPath: 'internal/agent/woca.go', initialLine: 125 })
    await flushPromises()
    await flushPromises()

    const fileCall = h.get.mock.calls.find(([u]: any[]) => u === '/repos/1/file') as any[]
    expect(fileCall).toBeTruthy()
    expect(fileCall[1].params.path).toBe('internal/agent/woca.go')
    expect(w.text()).toContain('internal/agent/woca.go')
    expect(w.text()).toContain('第 125 行')
    expect(w.find('[data-testid="code-editor-stub"]').attributes('data-reveal-line')).toBe('125')

    const dirs = w.findAll('button[aria-expanded]')
    expect(dirs.length).toBeGreaterThan(0)
    expect(dirs[0].attributes('aria-expanded')).toBe('true')
  })

  it('drops the highlight after the user opens a different file', async () => {
    const w = await render({ initialPath: 'internal/agent/woca.go', initialLine: 125 })
    await flushPromises()
    await flushPromises()
    const buttons = w.findAll('aside button')
    const other = buttons.find((b) => b.attributes('title') === 'README.md')
    expect(other).toBeTruthy()
    await other!.trigger('click')
    await flushPromises()
    expect(w.find('[data-testid="code-editor-stub"]').attributes('data-reveal-line')).toBe('0')
  })

  it('does not auto-open anything without a deep link', async () => {
    const w = await render()
    await flushPromises()
    expect(h.get.mock.calls.some(([u]: any[]) => u === '/repos/1/file')).toBe(false)
    expect(w.text()).toContain('在左侧选择文件查看内容')
  })
})
