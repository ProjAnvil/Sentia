// @vitest-environment jsdom
// SysreqTab.spec.ts (batch3 task E step 7): the repo-grouped system-requirement
// tab as an inject-based component — grouped rows (backend order, count badges,
// spec-version chips with final/reviewing styling, requirement-trace column with the ⚠
// ambiguity marker / technical-requirement dash), the §8.5/§9.8 empty-state
// policy (no attach → generate entry disabled + B2 guidance), the danger-confirmed
// delete, and the generate-defaults confirm semantics (cancel sends nothing;
// confirm posts /generate-defaults, toasts the created count and reloads through
// ctx.load()). The SysreqModal child opens through the exposed openCreate (the
// shell toolbar's forwarding entry) and closes on cancel.
import { describe, expect, it, vi, beforeEach, beforeAll } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { computed, ref } from 'vue'
import { createI18n } from 'vue-i18n'
import zh from '../../../../i18n/zh-CN'
import { FeatureDetailKey, type FeatureDetailCtx } from '../../useFeatureDetail'

vi.mock('../../../../api/http', () => ({
  api: { get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))
vi.mock('../../../../ui/feedback', () => ({
  toast: vi.fn(),
  confirmDialog: vi.fn(async () => true),
}))

import SysreqTab from '../SysreqTab.vue'
import { api } from '../../../../api/http'
import { toast, confirmDialog } from '../../../../ui/feedback'

beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

// ctx fixture: the field set SysreqTab injects; sysreqGroups mirrors the ctx's
// grouping logic (backend order preserved, grouped by repo_id).
function mountTab(f: {
  state?: string
  sysreqs?: any[]
  requirements?: any[]
  specVersions?: any[]
  canWrite?: boolean
} = {}) {
  const fid = computed(() => '7')
  const feature = ref<any>({ id: 7, title: '对公账户余额查询', state: f.state })
  const sysreqs = ref<any[]>(f.sysreqs ?? [])
  const requirements = ref<any[]>(f.requirements ?? [])
  const specVersions = ref<any[]>(f.specVersions ?? [])
  const allRepos = ref<any[]>([{ id: 101, name: 'core-banking' }, { id: 102, name: 'portal' }])
  const canWrite = computed(() => f.canWrite ?? true)
  const load = vi.fn()
  const sysreqGroups = computed(() => {
    const groups: { repoId: number; repoName: string; items: any[] }[] = []
    const idx = new Map<number, number>()
    for (const sr of sysreqs.value) {
      const rid = sr.repo_id || 0
      if (!idx.has(rid)) {
        idx.set(rid, groups.length)
        groups.push({ repoId: rid, repoName: sr.repo_name || `#${rid}`, items: [] })
      }
      groups[idx.get(rid)!].items.push(sr)
    }
    return groups
  })
  const reqAmbiguity = (rid: number) => requirements.value.find((r) => r.id === rid)?.ambiguity || ''
  const ctx = {
    fid, feature, sysreqs, requirements, specVersions, allRepos, canWrite, canDeliver: canWrite,
    deniedText: '无编辑权限', load, sysreqGroups, reqAmbiguity,
  } as unknown as FeatureDetailCtx
  const w = mount(SysreqTab, { global: { plugins: [i18n], provide: { [FeatureDetailKey as symbol]: ctx } } })
  return { w, load }
}

const SYSREQS = [
  { id: 11, repo_id: 101, repo_name: 'core-banking', requirement_id: 1, requirement_title: '余额查询', title: '余额查询-分片', description: '查询口径' },
  { id: 12, repo_id: 101, repo_name: 'core-banking', title: 'core 技术需求' },
  { id: 13, repo_id: 102, repo_name: 'portal', requirement_id: 2, requirement_title: '流水导出', title: '流水-分片', description: '' },
]
const SPECS = [
  { version: 3, content: 'c3', status: 'final', system_requirement_id: 11 },
  { version: 2, content: 'c2', status: 'reviewing', system_requirement_id: 13 },
]

beforeEach(() => {
  vi.clearAllMocks()
  ;(confirmDialog as ReturnType<typeof vi.fn>).mockReset()
  ;(confirmDialog as ReturnType<typeof vi.fn>).mockResolvedValue(true)
})

describe('SysreqTab', () => {
  it('confirms manual delivery only for the chosen unfinished shard', async () => {
    const { w, load } = mountTab({ state: 'implementing', sysreqs: [
      { ...SYSREQS[0], delivery_complete: true }, SYSREQS[1],
    ] })
    const actions = w.findAll('button').filter(b => b.text() === '人工完成')
    expect(actions).toHaveLength(1)
    await actions[0].trigger('click')
    await flushPromises()
    expect(confirmDialog).toHaveBeenCalled()
    expect(api.post).toHaveBeenCalledWith('/system-requirements/12/complete')
    expect(load).toHaveBeenCalled()
  })
  it('grouped rows: backend order preserved, count badges, spec chips final/reviewing, trace column with ambiguity ⚠ and technical dash', () => {
    const { w } = mountTab({
      sysreqs: SYSREQS,
      requirements: [{ id: 1, title: '余额查询', ambiguity: '金额口径待澄清' }, { id: 2, title: '流水导出' }],
      specVersions: SPECS,
    })
    // stats bar: system layer name + count + repo group count
    const stats = w.find('.flex.flex-wrap.gap-1\\.5')
    expect(stats.text()).toContain('系统需求 3')
    expect(stats.text()).toContain('微服务 2')

    const groups = w.findAll('.p-3.border-b')
    expect(groups.map((g) => g.find('button.link').text())).toEqual(['core-banking', 'portal'])
    expect(groups[0].find('.badge.badge-xs.badge-ghost').text()).toBe('2 条')

    const core = groups[0].findAll('tbody tr')
    // final shard chip renders badge-outline with the version; trace shows the entry title + ⚠
    expect(core[0].text()).toContain('余额查询-分片')
    expect(core[0].text()).toContain('spec v3')
    expect(core[0].find('.badge.font-mono').classes()).toContain('badge-outline')
    expect(core[0].text()).toContain('余额查询')
    expect(core[0].text()).toContain('⚠')
    // technical requirement without an entry → dash marker, no chip
    expect(core[1].text()).toContain('—（技术性需求）')
    expect(core[1].find('.badge.font-mono').exists()).toBe(false)
    // reviewing chip renders badge-warning
    const portal = groups[1].findAll('tbody tr')
    expect(portal[0].find('.badge.font-mono').classes()).toContain('badge-warning')
    expect(portal[0].text()).toContain('—') // empty description falls back to the dash
  })

  it('empty-state policy: no sysreqs → guidance prefix; generate entry disabled without B2 attach, enabled once a requirement carries repos', () => {
    const empty = mountTab({ requirements: [{ id: 1, title: '余额查询' }] })
    expect(empty.w.text()).toContain('暂无系统需求——')
    const btn = empty.w.findAll('button').find((b) => b.text() === '按需求条目一键默认拆分')!
    // nothing attached is a state condition: native :disabled + its own hint title
    // (permission denial rides the denied prop and is not under test here)
    expect(btn.attributes('disabled')).toBeDefined()
    expect(btn.attributes('title')).toBe('需求条目尚未归属微服务，请先在 B2 确认归属')
    expect(empty.w.text()).toContain('需求条目尚未归属微服务，请先在 B2 确认归属。')

    const attached = mountTab({ requirements: [{ id: 1, title: '余额查询', repos: [{ repo_id: 101, repo_name: 'core-banking' }] }] })
    const btn2 = attached.w.findAll('button').find((b) => b.text() === '按需求条目一键默认拆分')!
    expect(btn2.attributes('disabled')).toBeUndefined()
    expect(attached.w.text()).not.toContain('请先在 B2 确认归属。')
  })

  it('generateDefaults: confirm cancel sends nothing; confirm posts /generate-defaults, toasts the created count, reloads', async () => {
    const { w, load } = mountTab()
    ;(confirmDialog as ReturnType<typeof vi.fn>).mockResolvedValueOnce(false)
    await w.vm.generateDefaults()
    await flushPromises()
    expect(confirmDialog).toHaveBeenCalledWith(
      '将按「需求条目 × 微服务」1:1 展开补齐缺失的系统需求（幂等：已存在的组合不重复生成），生成后可继续编辑、拆分或改挂。',
      '一键默认拆分系统需求？',
    )
    expect(api.post).not.toHaveBeenCalled()
    expect(load).not.toHaveBeenCalled()

    ;(api.post as ReturnType<typeof vi.fn>).mockResolvedValueOnce({ data: { created: 4 } })
    await w.vm.generateDefaults()
    await flushPromises()
    expect(api.post).toHaveBeenCalledWith('/features/7/system-requirements/generate-defaults')
    expect(toast).toHaveBeenCalledWith('已补齐 4 条系统需求', 'success')
    expect(load).toHaveBeenCalledTimes(1)
  })

  it('generateDefaults error: toast the error, spinner clears', async () => {
    const { w, load } = mountTab()
    ;(api.post as ReturnType<typeof vi.fn>).mockRejectedValueOnce({ message: 'boom' })
    await w.vm.generateDefaults()
    await flushPromises()
    expect(toast).toHaveBeenCalledWith('boom', 'error')
    expect(load).not.toHaveBeenCalled()
    expect(w.vm.generating).toBe(false)
  })

  it('delete: danger confirm → DELETE /system-requirements/:id, toast and reload; cancel keeps the row flow silent', async () => {
    const { w, load } = mountTab({ sysreqs: SYSREQS, requirements: [] })
    const del = w.findAll('button').filter((b) => b.text() === '删除')
    ;(confirmDialog as ReturnType<typeof vi.fn>).mockResolvedValueOnce(false)
    await del[0].trigger('click')
    await flushPromises()
    expect(confirmDialog).toHaveBeenCalledWith('删除系统需求「余额查询-分片」？', '删除系统需求', { tone: 'danger' })
    expect(api.delete).not.toHaveBeenCalled()

    await del[0].trigger('click')
    await flushPromises()
    expect(api.delete).toHaveBeenCalledWith('/system-requirements/11')
    expect(toast).toHaveBeenCalledWith('已删除', 'success')
    expect(load).toHaveBeenCalledTimes(1)
  })

  it('exposed openCreate opens the SysreqModal child (the toolbar forwarding entry); cancel closes it without saving', async () => {
    const { w } = mountTab({ sysreqs: SYSREQS, requirements: [{ id: 1, title: '余额查询' }] })
    expect(w.find('dialog[open]').exists()).toBe(false)
    await w.vm.openCreate()
    await flushPromises()
    expect(w.find('dialog[open] h3').text()).toBe('新建系统需求')
    await w.find('dialog[open]').findAll('button').find((b) => b.text() === '取消')!.trigger('click')
    expect(w.find('dialog[open]').exists()).toBe(false)
  })

  it('row edit opens the modal prefilled; canWrite=false keeps buttons aria-disabled and swallows activation', async () => {
    const { w } = mountTab({ sysreqs: SYSREQS, requirements: [{ id: 1, title: '余额查询' }] })
    await w.findAll('button').find((b) => b.text() === '编辑')!.trigger('click')
    await flushPromises()
    expect(w.find('dialog[open] h3').text()).toBe('编辑系统需求')
    expect((w.find('dialog[open] input.input').element as HTMLInputElement).value).toBe('余额查询-分片')

    // denied rows: DeniedButton semantics (aria-disabled + btn-disabled + reason title);
    // the click never reaches openCreate — the exposed method itself is unguarded because
    // its other entry (the shell toolbar pair) is a DeniedButton too (disabled-semantics matrix)
    const denied = mountTab({ sysreqs: SYSREQS, requirements: [], canWrite: false })
    const editBtn = denied.w.findAll('button').find((b) => b.text() === '编辑')!
    const delBtn = denied.w.findAll('button').find((b) => b.text() === '删除')!
    expect(editBtn.attributes('aria-disabled')).toBe('true')
    expect(editBtn.classes()).toContain('btn-disabled')
    expect(editBtn.attributes('title')).toBe('无编辑权限')
    expect(delBtn.attributes('aria-disabled')).toBe('true')
    await editBtn.trigger('click')
    await delBtn.trigger('click')
    await flushPromises()
    expect(denied.w.find('dialog[open]').exists()).toBe(false)
    expect(confirmDialog).not.toHaveBeenCalled()
  })
})
