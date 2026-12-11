// @vitest-environment jsdom
// RedisKeys.spec.ts — page-level pin of the migrated cache-design page (design-auto-
// perception Task 15, spec §5.4; API renamed to /design/cache in platform-hardening §3): the
// cache-design page rides useDesignsCrud(/design/cache)
// + DesignStatusCell/DraftActionsCell, so a draft row exposes confirm/reject and a
// confirmed row exposes edit/delete. The PUT is a full replacement whose immutable echo
// set is redis-specific (repo_id + key_pattern — the natural key — while the content
// fields feature_id/ttl/value_struct/serialization/scenario come from the form; status
// and source never travel in the PUT: transitions go through confirm/reject, §4.4).
// Also pins the legacy specifics that must survive the migration (P1-7 focus/keyword
// jump, feature-title resolution, the AI-perceive toolbar wiring with kinds:['redis_key'])
// and the create POST body. Mirrors the EnumDesigns/DatabaseDesigns page coverage in
// useDesignsCrud.spec.ts (dialog shim + api mock precedents).
import { describe, it, expect, vi, beforeEach, beforeAll } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '../../i18n/zh-CN'

vi.mock('../../api/http', () => ({
  api: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))
vi.mock('../../ui/feedback', () => ({ toast: vi.fn(), confirmDialog: vi.fn() }))
// P1-7 jump reads route.query once on mount and rewrites the URL (FeatureDetail.spec precedent)
const routeMock = vi.hoisted(() => ({ params: {}, query: {} as Record<string, string> }))
const routerMock = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn() }))
vi.mock('vue-router', () => ({ useRoute: () => routeMock, useRouter: () => routerMock }))

import { api } from '../../api/http'
import { confirmDialog, toast } from '../../ui/feedback'
import RedisKeys from '../RedisKeys.vue'
import { useAuth } from '../../stores/auth'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

const apiGet = api.get as unknown as ReturnType<typeof vi.fn>
const apiPost = api.post as unknown as ReturnType<typeof vi.fn>
const apiPut = api.put as unknown as ReturnType<typeof vi.fn>
const apiDelete = api.delete as unknown as ReturnType<typeof vi.fn>
const confirmMock = confirmDialog as unknown as ReturnType<typeof vi.fn>
const toastMock = toast as unknown as ReturnType<typeof vi.fn>

// jsdom ships no dialog methods: shim the minimum AppModal relies on (useDesignsCrud.spec precedent)
beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
  // DataTable's jump scroll calls it; jsdom has no layout engine
  Element.prototype.scrollIntoView = function () {}
})

const REPOS = [{ id: 3, name: 'core' }]
const FEATURES = [{ id: 8, title: '余额功能' }]

function row(over: Record<string, any>) {
  return {
    id: 9, repo_id: 3, repo_name: 'core', feature_id: 8,
    key_pattern: 'acct:balance:{uid}', ttl: '300s', value_struct: 'string', serialization: 'json',
    scenario: 'account balance', status: 'draft', source: 'ai', ...over,
  }
}
const DRAFT = row({})
const CONFIRMED = row({ id: 10, key_pattern: 'acct:frozen:{uid}', status: 'confirmed', source: 'manual' })

function mountPage(list: any[] = [DRAFT, CONFIRMED], extras: Record<string, any> = {}) {
  apiGet.mockImplementation((url: string) =>
    Promise.resolve({
      data: url === '/design/cache' ? list : url === '/repos' ? REPOS : url === '/features' ? FEATURES : extras[url] ?? [],
    }))
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuth().user = { is_admin: true }
  return mount(RedisKeys, { global: { plugins: [i18n, pinia] } })
}

const rowOf = (w: ReturnType<typeof mountPage>, text: string) =>
  w.findAll('tbody tr').find((tr) => tr.text().includes(text))!

beforeEach(() => {
  vi.clearAllMocks()
  localStorage.clear()
  routeMock.query = {}
  apiPost.mockResolvedValue({ data: {} })
  apiPut.mockResolvedValue({ data: {} })
  apiDelete.mockResolvedValue({ data: {} })
  confirmMock.mockResolvedValue(false)
})

describe('RedisKeys — draft UI on the shared cells (spec §5.4)', () => {
  it('draft row: draft + AI-generated badges and the confirm/reject pair; confirm POSTs /design/cache/:id/confirm and reloads', async () => {
    const w = mountPage()
    await flushPromises()
    const tr = rowOf(w, 'acct:balance:{uid}')
    expect(tr.find('.badge-warning').text()).toBe('草稿')
    expect(tr.find('.badge-outline').text()).toBe('AI 生成')
    await tr.findAll('button').find((b) => b.text() === '确认')!.trigger('click')
    await flushPromises()
    expect(apiPost).toHaveBeenCalledWith('/design/cache/9/confirm')
    expect(apiGet.mock.calls.filter(([u]: any[]) => u === '/design/cache').length).toBeGreaterThanOrEqual(2) // reload
  })

  it('reject: danger confirm dialog with the key_pattern identity, then POST /design/cache/:id/reject', async () => {
    confirmMock.mockResolvedValue(true)
    const w = mountPage()
    await flushPromises()
    await rowOf(w, 'acct:balance:{uid}').findAll('button').find((b) => b.text() === '拒绝')!.trigger('click')
    await flushPromises()
    const [text, title, opts] = confirmMock.mock.calls[0]
    expect(text).toBe('拒绝后将删除该设计：acct:balance:{uid}')
    expect(title).toBe('拒绝设计')
    expect(opts).toEqual({ tone: 'danger', confirmText: '拒绝', cancelText: '取消' })
    expect(apiPost).toHaveBeenCalledWith('/design/cache/9/reject')
  })

  it('confirmed row: edit/delete pair (DeniedButton semantics), no draft disposal buttons', async () => {
    const w = mountPage()
    await flushPromises()
    const tr = rowOf(w, 'acct:frozen:{uid}')
    const labels = tr.findAll('button').map((b) => b.text())
    expect(labels).toEqual(['编辑', '删除'])
    expect(labels).not.toContain('确认')
  })

  it('delete confirmed row: danger dialog (redis delete copy) then DELETE /design/cache/:id', async () => {
    confirmMock.mockResolvedValue(true)
    const w = mountPage()
    await flushPromises()
    await rowOf(w, 'acct:frozen:{uid}').findAll('button').find((b) => b.text() === '删除')!.trigger('click')
    await flushPromises()
    const [text, , opts] = confirmMock.mock.calls[0]
    expect(text).toBe('删除缓存设计 acct:frozen:{uid}？')
    expect(opts).toEqual({ tone: 'danger', confirmText: '删除', cancelText: '取消' })
    expect(apiDelete).toHaveBeenCalledWith('/design/cache/10')
  })
})

describe('RedisKeys — edit dialog PUT echo body (e2e blind spot)', () => {
  it('echoes repo_id/key_pattern from the row, content fields from the form; status/source never travel', async () => {
    const w = mountPage([CONFIRMED])
    await flushPromises()
    await rowOf(w, 'acct:frozen:{uid}').findAll('button').find((b) => b.text() === '编辑')!.trigger('click')
    await flushPromises()
    const dlg = w.find('dialog[open]')
    expect(dlg.exists()).toBe(true)
    expect(dlg.text()).toContain('编辑 Redis Key 设计')
    // natural key + repo ownership are immutable: both lock while editing
    expect(dlg.find('input[disabled]').exists()).toBe(true) // key_pattern
    expect(dlg.find('select[disabled]').exists()).toBe(true) // repo
    await dlg.find('textarea').setValue('updated scenario')
    await w.findAll('button').find((b) => b.text() === '保存')!.trigger('click')
    await flushPromises()
    expect(apiPut).toHaveBeenCalledTimes(1)
    const [url, body] = apiPut.mock.calls[0]
    expect(url).toBe('/design/cache/10')
    expect(body).toEqual({
      id: 10,
      repo_id: 3, // echoed: PUT rejects repo changes
      key_pattern: 'acct:frozen:{uid}', // echoed: (repo_id, key_pattern) is the natural key
      feature_id: 8,
      ttl: '300s',
      value_struct: 'string',
      serialization: 'json',
      scenario: 'updated scenario', // from the form
    })
    expect(body).not.toHaveProperty('status')
    expect(body).not.toHaveProperty('source')
  })
})

describe('RedisKeys — create', () => {
  it('POST /design/cache receives the form object (repo default, feature 0 = none)', async () => {
    const w = mountPage([])
    await flushPromises()
    await w.findAll('button').find((b) => b.text() === '录入 Key 设计')!.trigger('click')
    await flushPromises()
    const dlg = w.find('dialog[open]')
    await dlg.findAll('input')[0].setValue('order:seq:{oid}') // first input = key_pattern
    await dlg.find('textarea').setValue('order sequence cache')
    await w.findAll('button').find((b) => b.text() === '保存')!.trigger('click')
    await flushPromises()
    expect(apiPost).toHaveBeenCalledWith('/design/cache', expect.objectContaining({
      repo_id: 3, feature_id: 0, key_pattern: 'order:seq:{oid}', scenario: 'order sequence cache',
    }))
  })
})

describe('RedisKeys — legacy specifics preserved through the migration', () => {
  it('feature column resolves titles from /features; repo column keeps the server-provided repo_name', async () => {
    const w = mountPage()
    await flushPromises()
    const tr = rowOf(w, 'acct:balance:{uid}')
    expect(tr.text()).toContain('余额功能')
    expect(tr.text()).toContain('core')
  })

  it('P1-7 jump: ?keyword+focus prefill the search and highlight the row, then the URL is cleaned', async () => {
    routeMock.query = { keyword: 'acct', focus: '9' }
    const w = mountPage()
    await flushPromises()
    const search = w.find('input[type="search"]')
    expect((search.element as HTMLInputElement).value).toBe('acct')
    // DataTable retries the highlight until the list lands (200ms ladder) — let one retry fire
    await new Promise((r) => setTimeout(r, 300))
    expect(w.find('tr[data-highlight]').exists()).toBe(true)
    expect(routerMock.replace).toHaveBeenCalledWith({ query: {} })
  })
})

describe('RedisKeys — AI perceive wiring (Task 15)', () => {
  it('toolbar menu dispatches all with kinds redis_key; the running strip replaces the table state', async () => {
    const w = mountPage()
    await flushPromises()
    const allItem = w.findAll('.dropdown-content button').find((b) => b.text() === '全部仓库 (1)')!
    expect(allItem).toBeTruthy()
    await allItem.trigger('click')
    expect(apiPost).toHaveBeenCalledWith('/perceive-batch', { all: true, kinds: ['redis_key'] })
    await flushPromises()
    // 202 accepted → optimistic running: strip visible with the status role
    expect(w.find('[role="status"]').exists()).toBe(true)
    w.unmount() // stop the poll timer before the suite ends
  })
})

describe('RedisKeys — terminal confirm-all via the adopted batch (spec §5.3)', () => {
  // Adopt path: a stored batch_id GETs once on mount; state=done with one still-draft
  // redis key presents the summary strip without any dispatch click.
  const BATCH_DONE = {
    state: 'done', total: 1, by_state: { done: 1 },
    repos: [{
      repo_id: 3, name: 'core', status: 'done', task_id: 77,
      drafts: { redis_key: 1 }, draft_ids: { redis_key: [9] }, error: null,
    }],
  }

  async function mountAdopted() {
    localStorage.setItem('perceive.batch.redis_key', '5')
    const w = mountPage([DRAFT, CONFIRMED], { '/perception/batch/5': BATCH_DONE })
    await flushPromises()
    return w
  }

  it('summary strip appears; confirm-all opens the default-tone dialog with per-repo counts, then POSTs /designs/confirm-batch and toasts both numbers', async () => {
    confirmMock.mockResolvedValue(true)
    apiPost.mockResolvedValue({ data: { confirmed: 1, skipped: 0, forbidden: [] } })
    const w = await mountAdopted()
    expect(w.find('.alert-success').exists()).toBe(true)
    await w.findAll('button').find((b) => b.text() === '全部确认 (1)')!.trigger('click')
    await flushPromises()
    const [text, title, opts] = confirmMock.mock.calls[0]
    expect(text).toBe('将确认本次探查产生的 1 条：core×1。页面其他草稿不受影响。')
    expect(title).toBe('确认本次探查的全部草稿？')
    expect(opts).toEqual({ confirmText: '全部确认 (1)', cancelText: '取消' }) // no tone key = default (non-danger)
    expect(apiPost).toHaveBeenCalledWith('/designs/confirm-batch', { items: [{ kind: 'redis_key', ids: [9] }] })
    expect(toastMock).toHaveBeenCalledWith('已确认 1 条，跳过 0 条', 'success')
    expect(apiGet.mock.calls.filter(([u]: any[]) => u === '/design/cache').length).toBeGreaterThanOrEqual(2) // reloaded once
    // Drained batch: the filter/confirm row disappears with the drafts it counted
    expect(w.text()).not.toContain('仅看草稿')
    w.unmount()
  })

  it('draft-only chip narrows the table client-side; dismissing the strip drops the filter with it', async () => {
    const w = await mountAdopted()
    expect(w.findAll('tbody tr')).toHaveLength(2)
    await w.findAll('button').find((b) => b.text().includes('仅看草稿'))!.trigger('click')
    const visible = w.findAll('tbody tr')
    expect(visible).toHaveLength(1) // the confirmed row is filtered out client-side, no reload
    expect(visible[0].text()).toContain('acct:balance:{uid}')
    // dismiss (hide-only for the strip) must not leave the table stuck on the draft slice
    await w.findAll('button').find((b) => b.attributes('aria-label') === '关闭')!.trigger('click')
    expect(w.findAll('tbody tr')).toHaveLength(2)
    expect(w.find('[role="status"]').exists()).toBe(false)
    w.unmount()
  })
})
