// @vitest-environment jsdom
// FileWorkbench.spec.ts — the implementation workbench's file tab (2026-11-22). Pins:
//   - list render from GET /pipelines/:id/files (+live flag headline);
//   - selection → per-file GET /pipelines/:id/file → line diff via ui/diff (old→new);
//   - ?file=<path> deep link restores the selection; selecting syncs the query;
//   - viewer states: binary / unavailable (archived worktree) / add-vs-del disabled views;
//   - the "writing now" row (writingPath prop) carries the spinner instead of +n/−m.
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'

vi.mock('../../../ui/monaco', () => ({
  loadMonaco: vi.fn(async () => ({
    editor: {
      createDiffEditor: vi.fn(() => ({ setModel: vi.fn(), dispose: vi.fn(), updateOptions: vi.fn() })),
      create: vi.fn(() => ({ setModel: vi.fn(), dispose: vi.fn(), updateOptions: vi.fn() })),
      createModel: vi.fn(() => ({ setValue: vi.fn(), dispose: vi.fn() })),
    },
  })),
}))
vi.mock('../../../api/pipelines', () => ({
  pipelineFiles: vi.fn(),
  pipelineFile: vi.fn(),
}))
const routeMock = vi.hoisted(() => ({ params: {}, query: {} as Record<string, string> }))
const routerMock = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn() }))
vi.mock('vue-router', () => ({ useRoute: () => routeMock, useRouter: () => routerMock }))
vi.mock('../../../ui/usePolling', () => ({
  usePolling: vi.fn(() => ({ start: vi.fn(), stop: vi.fn(), tick: vi.fn(), active: { value: false }, degraded: { value: false } })),
}))

import { pipelineFiles, pipelineFile } from '../../../api/pipelines'
import FileWorkbench from '../FileWorkbench.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const filesMock = pipelineFiles as unknown as ReturnType<typeof vi.fn>
const fileMock = pipelineFile as unknown as ReturnType<typeof vi.fn>

const FILES = [
  { path: 'src/cancel/handler.go', add: 64, del: 0 },
  { path: 'src/model.go', add: 41, del: 12 },
]

function mountBench(props: Record<string, any> = {}) {
  return mount(FileWorkbench, {
    props: { pid: 7, status: 'success', ...props },
    global: { plugins: [i18n] },
  })
}

beforeEach(() => {
  vi.clearAllMocks()
  routeMock.query = {}
  filesMock.mockResolvedValue({ data: { files: FILES, live: false } })
  fileMock.mockResolvedValue({
    data: { path: 'src/model.go', status: 'M', old: 'a\nb\n', new: 'a\nx\nb\n', add: 1, del: 1, binary: false, truncated: false, unavailable: false },
  })
})

describe('FileWorkbench', () => {
  it('renders the file list with +n/−m and the terminal headline; empty selection shows the pick hint', async () => {
    const w = mountBench()
    await flushPromises()
    const rows = w.findAll('[role=option]')
    expect(rows).toHaveLength(2)
    expect(rows[0].text()).toContain('handler.go')
    expect(rows[0].text()).toContain('+64')
    expect(w.text()).toContain('变更统计（共 2 个文件）')
    expect(w.text()).toContain('从左侧选择文件查看变更')
    w.unmount()
  })

  it('live runs show the live headline and the live banner over a non-empty list', async () => {
    filesMock.mockResolvedValue({ data: { files: FILES, live: true } })
    const w = mountBench({ status: 'coding' })
    await flushPromises()
    expect(w.text()).toContain('实时清单')
    expect(w.text()).toContain('正在实现中，内容可能继续变化')
    w.unmount()
  })

  it('selecting a file fetches the body, marks its A/M/D badge, renders the line diff, mirrors ?file=', async () => {
    const w = mountBench()
    await flushPromises()
    await w.findAll('[role=option]')[1].trigger('click')
    await flushPromises()
    expect(fileMock).toHaveBeenCalledWith(7, 'src/model.go', true)
    const sel = w.find('[role=option][aria-selected=true]')
    expect(sel.find('.badge').attributes('aria-label')).toBe('修改') // badge label upgraded from default M
    // line diff: the added line x renders with the + marker semantics (DiffView row classes)
    expect(w.find('.text-success').exists()).toBe(true)
    expect(routerMock.replace).toHaveBeenCalledWith({ query: { file: 'src/model.go' } })
    w.unmount()
  })

  it('?file= deep link restores the selection once the list lands', async () => {
    routeMock.query = { file: 'src/cancel/handler.go' }
    fileMock.mockResolvedValue({
      data: { path: 'src/cancel/handler.go', status: 'A', old: '', new: 'package cancel\n', add: 2, del: 0, binary: false, truncated: false, unavailable: false },
    })
    const w = mountBench()
    await flushPromises()
    expect(fileMock).toHaveBeenCalledWith(7, 'src/cancel/handler.go', true)
    expect(w.find('[role=option][aria-selected=true]').find('.badge').attributes('aria-label')).toBe('新增') // A badge label
    // A file: the "old file" view button is disabled
    const oldBtn = w.findAll('button').find((b) => b.text() === '旧文件')!
    expect(oldBtn.attributes('disabled')).toBeDefined()
    w.unmount()
  })

  it('binary and unavailable bodies render their graceful states, never a diff', async () => {
    fileMock.mockResolvedValue({ data: { path: 'logo.png', status: 'A', old: '', new: '', add: 0, del: 0, binary: true, truncated: false, unavailable: false } })
    let w = mountBench()
    await flushPromises()
    await w.findAll('[role=option]')[0].trigger('click')
    await flushPromises()
    expect(w.text()).toContain('二进制文件')
    w.unmount()

    fileMock.mockResolvedValue({ data: { path: 'x.go', status: 'M', old: '', new: '', add: 0, del: 0, binary: false, truncated: false, unavailable: true } })
    w = mountBench()
    await flushPromises()
    await w.findAll('[role=option]')[0].trigger('click')
    await flushPromises()
    expect(w.text()).toContain('工作区已归档')
    w.unmount()
  })

  it('immersive toggle swaps the lightweight DiffView for the lazy MonacoView', async () => {
    const w = mountBench()
    await flushPromises()
    await w.findAll('[role=option]')[1].trigger('click')
    await flushPromises()
    expect(w.findComponent({ name: 'MonacoView' }).exists()).toBe(false) // lightweight by default
    const toggle = w.findAll('button').find((b) => b.text() === '沉浸式')!
    await toggle.trigger('click')
    expect(toggle.attributes('aria-pressed')).toBe('true')
    await flushPromises()
    // The async wrapper and rAF-driven engine build have no fixed deadline.
    await vi.waitFor(() => expect(w.findComponent({ name: 'MonacoView' }).exists()).toBe(true))
    const mv = w.findComponent({ name: 'MonacoView' })
    expect(mv.props('mode')).toBe('diff')
    expect(mv.props('language')).toBe('go') // src/model.go → monaco 'go' language id
    w.unmount()
  })

  it('writingPath row swaps +n/−m for the writing spinner', async () => {
    const w = mountBench({ status: 'coding', writingPath: 'src/model.go' })
    await flushPromises()
    const row = w.findAll('[role=option]')[1]
    expect(row.find('.loading-spinner').exists()).toBe(true)
    expect(row.text()).not.toContain('+41')
    w.unmount()
  })
})
