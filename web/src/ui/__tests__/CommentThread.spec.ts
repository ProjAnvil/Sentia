// @vitest-environment jsdom
// CommentThread.spec.ts (ruling #3, 2026-11-20): the shared forum thread — list render
// (markdown body, edited badge, image thumbnail + document chip over authed blob URLs),
// the post flow (real comments.ts client → multipart FormData against the mocked api),
// author-or-admin inline edit, the collapsed toggle, and the (type, entityId) switch
// reload. The vditor-free surface means no MarkdownEditor here — the composer stays a
// plain textarea by design (forum quick-reply).
import { describe, expect, it, vi, beforeEach, beforeAll } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '../../i18n/zh-CN'

vi.mock('../../api/http', () => ({
  api: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.message || 'api error'),
}))
vi.mock('../feedback', () => ({ toast: vi.fn() }))

import { api } from '../../api/http'
import { toast } from '../feedback'
import { useAuth } from '../../stores/auth'
import CommentThread from '../CommentThread.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

const att = (name: string, file: string) => JSON.stringify([{ name, file }])
const COMMENTS = [
  {
    id: 5, entity_type: 'spec', entity_id: 11, author_id: 2, author: '张三',
    body: '**第一条**回复', attachments: att('截图.png', 'spec-1-11.png'), edited: true,
    created_at: '2026-11-20 10:00', updated_at: '2026-11-20 10:05',
  },
  {
    id: 6, entity_type: 'spec', entity_id: 11, author_id: 9, author: '李四',
    body: '附件见下', attachments: att('笔记.md', 'spec-2-11.md'), edited: false,
    created_at: '2026-11-20 11:00', updated_at: '2026-11-20 11:00',
  },
]

beforeAll(() => {
  // jsdom ships no blob URL support — stub the object-URL lifecycle the thread manages
  URL.createObjectURL = vi.fn(() => 'blob:mock')
  URL.revokeObjectURL = vi.fn()
})

beforeEach(() => {
  vi.clearAllMocks()
  ;(api.get as ReturnType<typeof vi.fn>).mockImplementation((url: string) => {
    if (url === '/comments/spec/11') return Promise.resolve({ data: COMMENTS })
    if (url.startsWith('/comment-files/')) return Promise.resolve({ data: new Blob(['x'], { type: 'application/octet-stream' }) })
    return Promise.resolve({ data: [] })
  })
  ;(api.post as ReturnType<typeof vi.fn>).mockResolvedValue({ data: {} })
  ;(api.put as ReturnType<typeof vi.fn>).mockResolvedValue({ data: { ok: true } })
})

function mountThread(props: Record<string, unknown> = {}) {
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuth().user = { id: 2, is_admin: false, name: '张三' } // author of comment 5, not admin
  const w = mount(CommentThread, {
    props: { type: 'spec', entityId: 11, ...props },
    global: { plugins: [i18n, pinia] },
  })
  return { w, pinia }
}

describe('CommentThread — list render', () => {
  it('loads on mount and renders items: author, time, edited badge, markdown body, blob-backed attachments', async () => {
    const { w } = mountThread()
    await flushPromises()
    expect(api.get).toHaveBeenCalledWith('/comments/spec/11', { _silent: true })

    const first = w.find('[data-testid="comment-item-5"]')
    expect(first.exists()).toBe(true)
    expect(first.text()).toContain('张三')
    expect(first.text()).toContain('2026-11-20 10:00')
    expect(first.find('.badge').text()).toBe('已编辑')
    // body renders through markdown.ts (**bold** → <strong>) into .md-body
    expect(first.find('.md-body strong').text()).toBe('第一条')

    // attachments: the image warms an authed blob and renders as a new-tab thumbnail;
    // the document renders as a download chip
    expect(api.get).toHaveBeenCalledWith('/comment-files/spec-1-11.png', { _silent: true, responseType: 'blob' })
    const imgLink = first.find('a[target="_blank"]')
    expect(imgLink.attributes('rel')).toBe('noopener')
    expect(imgLink.find('img').attributes('src')).toBe('blob:mock')
    const docChip = w.find('[data-testid="comment-item-6"] a[download="笔记.md"]')
    expect(docChip.text()).toContain('笔记.md')
  })

  it('empty thread shows the guide copy', async () => {
    ;(api.get as ReturnType<typeof vi.fn>).mockResolvedValue({ data: [] })
    const { w } = mountThread()
    await flushPromises()
    expect(w.text()).toContain('还没有回复，抢沙发')
    expect(w.find('[data-testid="comment-item-5"]').exists()).toBe(false)
  })
})

describe('CommentThread — post flow', () => {
  it('send posts multipart FormData (body field) through the comments client, toasts, clears and reloads', async () => {
    const { w } = mountThread()
    await flushPromises()
    ;(api.get as ReturnType<typeof vi.fn>).mockClear()

    await w.find('[data-testid="comment-input"]').setValue('新回复：补充边界场景')
    await w.find('[data-testid="comment-send"]').trigger('click')
    await flushPromises()

    expect(api.post).toHaveBeenCalledTimes(1)
    const [url, form, cfg] = (api.post as ReturnType<typeof vi.fn>).mock.calls[0]
    expect(url).toBe('/comments/spec/11')
    expect(form).toBeInstanceOf(FormData)
    expect(form.get('body')).toBe('新回复：补充边界场景')
    expect(cfg).toEqual({ _silent: true, headers: { 'Content-Type': 'multipart/form-data' } })
    expect(toast).toHaveBeenCalledWith('回复已发送', 'success')
    // composer cleared + list refreshed
    expect((w.find('[data-testid="comment-input"]').element as HTMLTextAreaElement).value).toBe('')
    expect(api.get).toHaveBeenCalledWith('/comments/spec/11', { _silent: true })
  })

  it('empty body keeps the send button disabled (no request)', async () => {
    const { w } = mountThread()
    await flushPromises()
    expect(w.find('[data-testid="comment-send"]').attributes('disabled')).toBeDefined()
    expect(api.post).not.toHaveBeenCalled()
  })
})

describe('CommentThread — author-or-admin inline edit', () => {
  it("the author sees the edit entry (not on others' comments); save PUTs and reloads", async () => {
    const { w } = mountThread()
    await flushPromises()

    // user id 2 authored comment 5 only; comment 6 (author_id 9) gets no entry
    expect(w.find('[data-testid="comment-edit-5"]').exists()).toBe(true)
    expect(w.find('[data-testid="comment-edit-6"]').exists()).toBe(false)

    await w.find('[data-testid="comment-edit-5"]').trigger('click')
    await w.find('[data-testid="comment-item-5"] textarea').setValue('改后的内容')
    ;(api.get as ReturnType<typeof vi.fn>).mockClear()
    await w.find('[data-testid="comment-edit-save-5"]').trigger('click')
    await flushPromises()

    expect(api.put).toHaveBeenCalledWith('/comments/5', { body: '改后的内容' })
    expect(toast).toHaveBeenCalledWith('回复已更新', 'success')
    expect(api.get).toHaveBeenCalledWith('/comments/spec/11', { _silent: true })
  })
})

describe('CommentThread — collapsed toggle + entity switch', () => {
  it('collapsed starts as a count row; expanding reveals the thread', async () => {
    const { w } = mountThread({ collapsed: true })
    await flushPromises()
    // the list still loaded (the count needs it) but only the toggle renders
    expect(w.find('[data-testid="comment-item-5"]').exists()).toBe(false)
    const toggle = w.find('button')
    expect(toggle.text()).toContain('展开讨论（2）')
    await toggle.trigger('click')
    expect(w.find('[data-testid="comment-item-5"]').exists()).toBe(true)
  })

  it('a (type, entityId) change swaps the thread wholesale', async () => {
    const { w } = mountThread()
    await flushPromises()
    await w.setProps({ entityId: 12 })
    await flushPromises()
    expect(api.get).toHaveBeenCalledWith('/comments/spec/12', { _silent: true })
    // entityId 12 answers empty → the stale items are gone
    expect(w.find('[data-testid="comment-item-5"]').exists()).toBe(false)
  })
})
