// @vitest-environment jsdom
// FeatureHeaderCard.spec.ts (batch3 task E step 10): the inject-based header
// card — title/state badge/link-chain chips (project/sprint open their pages in
// a NEW TAB via key-resolved anchors, ruling #2), the sprint re-attach select
// (options + full-update confirm + rollback on cancel/error), the microservice
// union area (declared ∪ derived, source labels, empty state, repo jumps via
// jumpEntity), the action bar (dispatch gated on spec_status final; RBAC
// btn-disabled + denied titles), and the two-step status advancement
// (danger-confirmed advanceFeature → toast + ctx.load()). The three child
// modals are real components; the dialog shim keeps AppModal running
// (FeatureDetail.spec pattern).
import { describe, expect, it, vi, beforeEach, beforeAll } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { computed, ref } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'
import { FeatureDetailKey, type FeatureDetailCtx } from '../useFeatureDetail'

vi.mock('../../../api/http', () => ({
  api: { get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))
vi.mock('../../../ui/feedback', () => ({
  toast: vi.fn(),
  confirmDialog: vi.fn(async () => true),
}))
vi.mock('../../../ui/jump', () => ({ jumpEntity: vi.fn() }))
// Ruling #2: the project/sprint chips resolve key-shaped hrefs through router.resolve
const routerMock = vi.hoisted(() => ({
  push: vi.fn(),
  resolve: vi.fn((to: any) => ({ href: typeof to === 'string' ? to : String(to?.path || '') })),
}))
vi.mock('vue-router', () => ({ useRouter: () => routerMock }))
// PRD documents card (multiformat §8) rides the header but owns its spec — stub it here so
// this file keeps exercising the header card alone (no docs fixtures needed).
vi.mock('../PrdDocsCard.vue', () => ({
  default: { name: 'PrdDocsCardStub', props: ['featureId'], template: '<div class="prd-docs-stub"></div>' },
}))

import FeatureHeaderCard from '../FeatureHeaderCard.vue'
import { api } from '../../../api/http'
import { toast, confirmDialog } from '../../../ui/feedback'
import { jumpEntity } from '../../../ui/jump'

beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

// ctx fixture: the field set the card injects; derivedRepos mirrors the ctx's
// requirement_repos inference map, repoNameOf resolves names against allRepos.
function mountCard(f: {
  feature?: any
  runs?: any[]
  artifacts?: any
  sprints?: any[]
  featureRepoIds?: number[]
  requirements?: any[]
  canWrite?: boolean
} = {}) {
  const feature = ref<any>(f.feature ?? { id: 7, title: '对公账户余额查询', state: 'draft', project_id: 1, project_name: '核心系统', iteration_id: 0, description: 'PRD 描述' })
  const runs = ref<any[]>(f.runs ?? [])
  const artifacts = ref<any>(f.artifacts ?? {})
  const sprints = ref<any[]>(f.sprints ?? [])
  const sprintPick = ref(feature.value.iteration_id || 0)
  const canWrite = computed(() => f.canWrite ?? true)
  const allRepos = ref<any[]>([{ id: 101, name: 'core-banking' }, { id: 102, name: 'portal' }])
  const featureRepoIds = ref<number[]>(f.featureRepoIds ?? [101])
  const requirements = ref<any[]>(f.requirements ?? [
    { id: 3, title: '余额查询', repos: [{ repo_id: 102, repo_name: 'portal' }] },
  ])
  const derivedRepos = computed(() => {
    const m = new Map<number, string>()
    for (const r of requirements.value) for (const rr of r.repos || []) m.set(rr.repo_id, rr.repo_name)
    return m
  })
  const repoNameOf = (id: number) => allRepos.value.find((r) => r.id === id)?.name || derivedRepos.value.get(id) || `#${id}`
  const load = vi.fn()
  const ctx = {
    fid: computed(() => '7'),
    feature, runs, artifacts, sprints, sprintPick,
    canWrite, deniedText: '无编辑权限', allRepos, featureRepoIds,
    derivedRepos, repoNameOf, load,
  } as unknown as FeatureDetailCtx
  // pinia rides along since ruling #2: the chips warm their keys through the entityKeys
  // bridges, whose project side reads the useProject option store
  const pinia = createPinia()
  setActivePinia(pinia)
  const w = mount(FeatureHeaderCard, { global: { plugins: [i18n, pinia], provide: { [FeatureDetailKey as symbol]: ctx } } })
  return { w, load, feature, sprintPick }
}

beforeEach(() => {
  vi.clearAllMocks()
  // key-bridge feeds (ruling #2 hrefs): projects option list + sprint list rows carry keys
  ;(api.get as ReturnType<typeof vi.fn>).mockImplementation((url: string) => {
    if (url === '/projects') return Promise.resolve({ data: [{ id: 1, key: 'P0001', name: '核心系统' }] })
    if (url === '/sprints') return Promise.resolve({ data: [{ id: 4, key: 'SP0004', name: '版本规划 4' }] })
    return Promise.resolve({ data: [] })
  })
  ;(api.put as ReturnType<typeof vi.fn>).mockResolvedValue({ data: {} })
  ;(api.post as ReturnType<typeof vi.fn>).mockResolvedValue({ data: {} })
})

describe('FeatureHeaderCard', () => {
  it('renders the identity row: title, state badge, project/sprint chips, description; chips are new-tab anchors (ruling #2)', async () => {
    const { w } = mountCard({
      feature: { id: 7, key: 'F0007', title: '对公账户余额查询', state: 'draft', project_id: 1, project_name: '核心系统', iteration_id: 4, sprint_name: '版本规划 4', description: 'PRD 描述' },
    })
    await flushPromises()
    // human-key cutover: identity row leads with the key badge instead of #id
    expect(w.find('h3').text()).toBe('F0007 对公账户余额查询')
    expect(w.findAll('.card-body .badge').map((b) => b.text())).toContain('草稿')
    expect(w.text()).toContain('核心系统')
    expect(w.text()).toContain('版本规划 4')
    // description renders through the markdown pipeline since 2026-11-21 (create rides
    // MarkdownEditor) — plain text passes through verbatim inside the view container
    expect(w.find('.markdown-view').text()).toBe('PRD 描述')

    // project chip: key-resolved ?focus href opening a new tab (jumpEntity is retired here)
    const proj = w.findAll('a.badge').find((a) => a.text() === '核心系统')!
    expect(proj.attributes('target')).toBe('_blank')
    expect(proj.attributes('rel')).toBe('noopener')
    expect(proj.attributes('href')).toBe('/materials/projects?focus=P0001&keyword=%E6%A0%B8%E5%BF%83%E7%B3%BB%E7%BB%9F')
    expect(proj.attributes('title')).toContain('在新标签页打开')
    // sprint chip likewise targets /sprints with the sprint key
    const sprint = w.findAll('a.badge').find((a) => a.text() === '版本规划 4')!
    expect(sprint.attributes('target')).toBe('_blank')
    expect(sprint.attributes('href')).toBe('/sprints?focus=SP0004&keyword=%E7%89%88%E6%9C%AC%E8%A7%84%E5%88%92%204')
    expect(jumpEntity).not.toHaveBeenCalled()
  })

  it('no-sprint chip shows when unattached; the re-attach select lists ctx sprints', async () => {
    const { w } = mountCard({ sprints: [{ id: 4, name: '版本规划 4' }, { id: 5, name: '版本规划 5' }] })
    expect(w.text()).toContain('未关联版本规划')
    const sel = w.find('select.select-xs')
    const opts = sel.findAll('option')
    expect(opts.map((o) => o.text())).toEqual(['（不关联版本规划）', '版本规划 4', '版本规划 5'])
  })

  it('sprint re-attach: confirm → full-feature PUT with the new iteration_id, toast + reload; cancel rolls the select back', async () => {
    const { w, load, sprintPick } = mountCard({ sprints: [{ id: 4, name: '版本规划 4' }] })
    const sel = w.find('select.select-xs')
    await sel.setValue('4')
    await flushPromises()
    expect(confirmDialog).toHaveBeenCalledWith('将「对公账户余额查询」的版本规划调整为「版本规划 4」？', '调整版本规划')
    expect(api.put).toHaveBeenCalledWith('/features/7', expect.objectContaining({ iteration_id: 4, title: '对公账户余额查询' }))
    expect(toast).toHaveBeenCalledWith('版本规划已更新', 'success')
    expect(load).toHaveBeenCalledTimes(1)

    ;(confirmDialog as ReturnType<typeof vi.fn>).mockResolvedValueOnce(false)
    await sel.setValue('0')
    await flushPromises()
    expect(sprintPick.value).toBe(0) // rolled back to the feature's iteration_id
  })

  it('microservice area: declared ∪ derived union with source labels and repo jumps; empty state when neither', async () => {
    const { w } = mountCard({ featureRepoIds: [101] }) // derived 102 rides the requirement fixture
    expect(w.text()).toContain('core-banking')
    expect(w.text()).toContain('声明')
    // Text-noise pass (2026-11-20): the source label folds into the badge title, no 10px text row
    const srcBadge = w.findAll('button.badge').find((b) => b.text() === 'core-banking')!
    expect(srcBadge.attributes('title')).toContain('PRD 声明')
    const derivedBadge = w.findAll('button.badge').find((b) => b.text() === 'portal')!
    expect(derivedBadge.attributes('title')).toContain('条目归属') // Source folded into the badge title (text-noise 2026-11-20)
    await w.findAll('button').find((b) => b.text() === 'portal')!.trigger('click')
    expect(jumpEntity).toHaveBeenCalledWith(expect.anything(), 'repo', 102, 'portal')

    const bare = mountCard({ featureRepoIds: [], requirements: [] })
    expect(bare.w.text()).toContain('（未声明；B2 归属需求条目后自动并入）')
  })

  it('action bar: no workflow start entry anymore (runs launch on /workflows); dispatch gated on spec_status final', async () => {
    const busy = mountCard({ runs: [{ id: 1, status: 'running' }] })
    expect(busy.w.findAll('button').some((b) => b.text() === '启动 Workflow')).toBe(false)

    const reviewing = mountCard({ artifacts: { spec_status: 'reviewing' } })
    const dispatch = reviewing.w.findAll('button').find((b) => b.text() === '下发执行')!
    expect(dispatch.attributes('disabled')).toBeDefined()
    expect(dispatch.attributes('title')).toBe('spec 未定稿')
  })

  it('RBAC: canWrite=false → aria-disabled + btn-disabled class + denied title on upload/declare, select disabled', async () => {
    const { w } = mountCard({ canWrite: false })
    expect(w.find('select.select-xs').attributes('disabled')).toBeDefined()
    const declare = w.findAll('button').find((b) => b.text() === '声明')!
    expect(declare.attributes('aria-disabled')).toBe('true')
    expect(declare.classes()).toContain('btn-disabled')
    expect(declare.attributes('title')).toBe('无编辑权限')
    const upload = w.findAll('button').find((b) => b.text() === '上传 PRD')!
    expect(upload.attributes('aria-disabled')).toBe('true')
    expect(upload.classes()).toContain('btn-disabled')
  })

  it('advance: pick target → danger confirm → advanceFeature, toast + load; advance button disabled until picked', async () => {
    const { w, load } = mountCard()
    const sel = w.find('select.select-sm.w-44')
    expect(sel.findAll('option').map((o) => o.text())).toEqual(['手动推进状态…', '已出 spec', '已排期', '测试中', '已验收', '已发布', '已归档'])
    const btn = w.findAll('button').find((b) => b.text() === '推进')!
    expect(btn.attributes('disabled')).toBeDefined()

    await sel.setValue('specified')
    expect(w.findAll('button').find((b) => b.text().includes('推进到'))!.text()).toBe('推进到「已出 spec」')
    await w.findAll('button').find((b) => b.text().includes('推进到'))!.trigger('click')
    await flushPromises()
    expect(confirmDialog).toHaveBeenCalledWith(
      '当前状态「草稿」将推进为「已出 spec」。状态只能向前推进，完成后无法回退。',
      '推进业务需求状态？',
      { tone: 'danger', confirmText: '确认推进' },
    )
    expect(api.post).toHaveBeenCalledWith('/features/7/advance', { to: 'specified' })
    expect(toast).toHaveBeenCalledWith('已推进到「已出 spec」', 'success')
    expect(load).toHaveBeenCalledTimes(1)
  })
})
