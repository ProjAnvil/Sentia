// @vitest-environment jsdom
// DocsView.spec.ts (docs-unification 2026-11-20): the unified docs browser both pages share —
// pins the per-kind column sets (spec 5 / plan 6), the two doc-status badges plus the
// not-generated dash, the lazy version panel, the finalize gating (prd:write + reviewing-only)
// and the ?sr deep link (opens after load, dropped on close). Teleport is stubbed in place so
// the DetailPanel renders inside the wrapper (PipelinesNew.spec mocking precedent).
// Ruling #2 (2026-11-20): the feature/SR links are real new-tab anchors → router.resolve is
// mocked too. Ruling #4: the manual editor is MarkdownEditor (stubbed with a v-model textarea).
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises, type VueWrapper } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'

vi.mock('../../../api/http', () => ({
  api: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))
vi.mock('../../../ui/feedback', () => ({
  toast: vi.fn(),
  confirmDialog: vi.fn(async () => true),
}))
// MarkdownEditor stub (ruling #4): a v-model textarea keeps the edit-flow tests driving
// drafts through setValue; the real editor has its own spec (ui/__tests__/MarkdownEditor.spec)
vi.mock('../../../ui/MarkdownEditor.vue', () => ({
  default: {
    name: 'MarkdownEditor',
    props: { modelValue: { type: String, default: '' }, placeholder: String, minHeight: String, toolbar: Array },
    emits: ['update:modelValue'],
    template: '<textarea class="textarea textarea-bordered w-full font-mono text-xs" :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)"></textarea>',
  },
}))
// router mocked, never executed (PipelinesNew.spec precedent); resolve feeds the new-tab anchors
const routeMock = vi.hoisted(() => ({ params: {}, query: {} as Record<string, string> }))
const routerMock = vi.hoisted(() => ({
  push: vi.fn(),
  replace: vi.fn(),
  resolve: vi.fn((to: any) => ({ href: typeof to === 'string' ? to : String(to?.path || '') })),
}))
vi.mock('vue-router', () => ({ useRoute: () => routeMock, useRouter: () => routerMock }))

import { api } from '../../../api/http'
import { toast, confirmDialog } from '../../../ui/feedback'
import { useAuth } from '../../../stores/auth'
import DocsView from '../DocsView.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

// Unified row shape (GET /system-requirements | /tasks): one row per system requirement with
// the page kind's latest doc version + status.
const row = (over: Record<string, any>) => ({
  id: 11, key: 'SR0011', feature_id: 7, feature_key: 'F0007', feature_title: '对公账户余额查询',
  project_id: 1, project_key: 'P0001', repo_id: 101, repo_name: 'core-banking', title: '余额查询-核心',
  latest_version: 2, latest_status: 'final', updated_at: '2026-11-20 10:00', ...over,
})
const ROWS = [
  row({ id: 11, key: 'SR0011', latest_version: 2, latest_status: 'final' }),
  row({ id: 12, key: 'SR0012', title: '流水导出-门户', latest_version: 1, latest_status: 'reviewing' }),
  row({ id: 13, key: 'SR0013', title: '风控校验', latest_version: 0, latest_status: '' }),
]
// Version history (backend order: newest first) — two statuses per the ruling. SR 11's latest
// is final; SR 12's latest is reviewing (the finalize-ready state).
const SPEC_VERSIONS = [
  { version: 2, content: 'spec v2 body', status: 'final', system_requirement_id: 11, created_at: '2026-11-20 09:00' },
  { version: 1, content: 'spec v1 body', status: 'reviewing', system_requirement_id: 11, created_at: '2026-11-19 09:00' },
  { version: 1, content: 'spec twelve v1 body', status: 'reviewing', system_requirement_id: 12, created_at: '2026-11-18 09:00' },
]
const PLAN_VERSIONS = [
  { version: 3, content: 'plan v3 body', status: 'reviewing', system_requirement_id: 11, created_at: '2026-11-20 11:00' },
]

beforeEach(() => {
  vi.clearAllMocks()
  routeMock.query = {}
  routeMock.params = {}
  ;(api.get as ReturnType<typeof vi.fn>).mockImplementation((url: string, cfg?: any) => {
    if (url === '/system-requirements') return Promise.resolve({ data: ROWS })
    if (url === '/tasks') return Promise.resolve({ data: [ROWS[0]] })
    if (url === '/repos') return Promise.resolve({ data: { items: [{ id: 101, name: 'core-banking' }] } })
    if (url === '/features/7/specs') return Promise.resolve({ data: SPEC_VERSIONS })
    if (url === '/features/7/plans') return Promise.resolve({ data: PLAN_VERSIONS })
    return Promise.resolve({ data: [] })
  })
  ;(api.put as ReturnType<typeof vi.fn>).mockResolvedValue({ data: { version: 1, status: 'final' } })
})

async function mountView(kind: 'spec' | 'plan', admin = true): Promise<VueWrapper<any>> {
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuth().user = admin ? { id: 1, is_admin: true } : { id: 2 } // non-admin, no matrix/groups → can() false
  const w = mount(DocsView, {
    props: { kind },
    global: { plugins: [i18n, pinia], stubs: { teleport: true } },
  })
  await flushPromises()
  return w
}

describe('DocsView — unified table (both kinds)', () => {
  it('spec kind: exactly 5 columns (title/business requirement/service/status/updated); plan kind adds system requirement (6)', async () => {
    const spec = await mountView('spec')
    let ths = spec.findAll('thead th')
    expect(ths.map((h) => h.text())).toEqual(['标题', '业务需求', '所属微服务', '状态', '更新时间'])

    const plan = await mountView('plan')
    ths = plan.findAll('thead th')
    expect(ths.map((h) => h.text())).toEqual(['标题', '业务需求', '系统需求', '所属微服务', '状态', '更新时间'])
    // plan-only SR key badge cell: plan rows carry the SR key linking to the spec page
    expect(plan.find('[data-testid="shard-row-11"]').text()).toContain('SR0011')
    expect(spec.find('[data-testid="shard-row-11"]').text()).not.toContain('SR0011')
  })

  it('list endpoint follows the kind: GET /system-requirements (spec) vs /tasks (plan)', async () => {
    await mountView('spec')
    expect(api.get).toHaveBeenCalledWith('/system-requirements', { _silent: true })
    ;(api.get as ReturnType<typeof vi.fn>).mockClear()
    await mountView('plan')
    expect(api.get).toHaveBeenCalledWith('/tasks', { _silent: true })
  })

  it('status column: final -> badge-success final copy, reviewing -> badge-warning review copy, no doc -> muted dash titled not-generated', async () => {
    const w = await mountView('spec')
    // locate the status badge by its text (the row also carries the feature-key ghost badge)
    const statusBadge = (id: number) =>
      w.find(`[data-testid="shard-row-${id}"]`).findAll('.badge').find((b) => ['定稿', '评审中'].includes(b.text()))
    expect(statusBadge(11)!.classes()).toContain('badge-success')
    expect(statusBadge(11)!.text()).toBe('定稿')
    expect(statusBadge(12)!.classes()).toContain('badge-warning')
    expect(statusBadge(12)!.text()).toBe('评审中')
    expect(statusBadge(13)).toBeUndefined()
    const none = w.find('[data-testid="shard-row-13"]')
    expect(none.text()).toContain('—')
    expect(none.find('.text-base-content\\/40').attributes('title')).toBe('未生成')
  })

  it('ruling #2: the feature link and the plan-page SR badge are new-tab anchors (router.resolve hrefs)', async () => {
    const spec = await mountView('spec')
    const featureLink = spec.find('[data-testid="shard-row-11"] a[target="_blank"]')
    expect(featureLink.attributes('rel')).toBe('noopener')
    expect(featureLink.attributes('href')).toBe('/projects/P0001/features/F0007')
    expect(featureLink.attributes('title')).toContain('在新标签页打开')
    // spec page rows carry no SR badge (plan only)
    expect(spec.find('[data-testid="shard-row-11"] a.badge').exists()).toBe(false)

    const plan = await mountView('plan')
    const srLink = plan.find('[data-testid="shard-row-11"] a.badge')
    expect(srLink.attributes('target')).toBe('_blank')
    expect(srLink.attributes('href')).toBe('/system-requirements?sr=SR0011')
  })

  it('ruling #3: the detail panel mounts the per-kind comment thread (spec vs plan entity ids)', async () => {
    const w = await mountView('spec')
    await w.find('[data-testid="shard-row-11"]').trigger('click')
    await flushPromises()
    expect(w.find('[data-testid="comment-thread"]').exists()).toBe(true)
    expect(api.get).toHaveBeenCalledWith('/comments/spec/11', { _silent: true })

    const plan = await mountView('plan')
    await plan.find('[data-testid="shard-row-11"]').trigger('click')
    await flushPromises()
    expect(api.get).toHaveBeenCalledWith('/comments/plan/11', { _silent: true })
  })
})

describe('DocsView — detail panel + finalize', () => {
  it('row click opens the panel: lazy version fetch filtered to the row, version select + status chip + content', async () => {
    const w = await mountView('spec')
    await w.find('[data-testid="shard-row-11"]').trigger('click')
    await flushPromises()
    expect(api.get).toHaveBeenCalledWith('/features/7/specs', { _silent: true, params: { system_requirement_id: 11 } })
    expect(w.find('[data-testid="detail-panel"]').exists()).toBe(true)
    expect(w.find('[data-testid="shard-version-select"]').exists()).toBe(true)
    // newest version selected by default: content + the final chip
    expect(w.find('[data-testid="shard-content"]').text()).toBe('spec v2 body')
    expect(w.find('[data-testid="detail-panel"] .badge.badge-success').text()).toBe('定稿')
    // the panel opening writes the shareable ?sr param (replace)
    expect(routerMock.replace).toHaveBeenCalledWith({ query: { sr: 'SR0011' } })
  })

  it('plan kind fetches /features/:id/plans (no query param) and filters client-side by system_requirement_id', async () => {
    const w = await mountView('plan')
    await w.find('[data-testid="shard-row-11"]').trigger('click')
    await flushPromises()
    expect(api.get).toHaveBeenCalledWith('/features/7/plans', { _silent: true, params: {} })
    expect(w.find('[data-testid="shard-content"]').text()).toBe('plan v3 body')
  })

  it('finalize gating: hidden while the selected version is final, appears on a reviewing version, PUTs kind and refetches', async () => {
    const w = await mountView('spec')
    await w.find('[data-testid="shard-row-11"]').trigger('click')
    await flushPromises()
    // newest (v2) is final → chip only, no finalize button; switching to the reviewing v1 shows it
    expect(w.find('[data-testid="doc-finalize-btn"]').exists()).toBe(false)
    await w.find('[data-testid="shard-version-select"]').setValue('1')
    expect(w.find('[data-testid="doc-finalize-btn"]').exists()).toBe(true)

    // SR 12's latest is reviewing → the real flow: finalize flips it to final
    await w.find('[data-testid="shard-row-12"]').trigger('click')
    await flushPromises()
    expect(w.find('[data-testid="doc-finalize-btn"]').exists()).toBe(true)
    await w.find('[data-testid="doc-finalize-btn"]').trigger('click')
    await flushPromises()
    expect(confirmDialog).toHaveBeenCalledTimes(1)
    expect(api.put).toHaveBeenCalledWith('/system-requirements/12/finalize', { kind: 'spec' }, { _silent: true })
    expect(toast).toHaveBeenCalledWith('v1 已定稿', 'success')
    // versions refetched after finalize (and the list reloaded for the row status)
    const getCalls = (api.get as ReturnType<typeof vi.fn>).mock.calls as [string][]
    expect(getCalls.filter(([u]) => u === '/features/7/specs').length).toBe(3)
    expect(getCalls.filter(([u]) => u === '/system-requirements').length).toBe(2)
  })

  it('prd:write lacking → readonly badge instead of edit/revise/finalize affordances', async () => {
    const w = await mountView('spec', false)
    await w.find('[data-testid="shard-row-12"]').trigger('click')
    await flushPromises()
    const panel = w.find('[data-testid="detail-panel"]')
    expect(panel.text()).toContain('只读')
    expect(w.find('[data-testid="shard-edit-btn"]').exists()).toBe(false)
    expect(w.find('[data-testid="shard-revise-btn"]').exists()).toBe(false)
    expect(w.find('[data-testid="doc-finalize-btn"]').exists()).toBe(false)
  })
})

describe('DocsView — ?sr URL-shareable detail', () => {
  it('?sr=<SR key> opens the panel after the list loads (numeric ids accepted); closing drops the param', async () => {
    routeMock.query = { sr: 'SR0012' }
    const w = await mountView('spec')
    await flushPromises()
    expect(w.find('[data-testid="detail-panel"]').exists()).toBe(true)
    expect(w.find('[data-testid="shard-content"]').exists()).toBe(true)
    // the query persists while the panel is open (only the open write touched it)
    expect(routerMock.replace).not.toHaveBeenCalled()

    await w.find('[data-testid="detail-panel-close"]').trigger('click')
    await flushPromises()
    expect(routerMock.replace).toHaveBeenCalledWith({ query: {} })
    expect(w.find('[data-testid="detail-panel"]').exists()).toBe(false)
  })

  it('numeric ?sr=<id> resolves the same row', async () => {
    routeMock.query = { sr: '11' }
    const w = await mountView('spec')
    await flushPromises()
    expect(w.find('[data-testid="detail-panel"]').exists()).toBe(true)
    expect(w.find('[data-testid="shard-content"]').text()).toBe('spec v2 body')
  })
})
