// @vitest-environment jsdom
// PlanTab.spec.ts (batch3 task E step 8): the plan tab as an inject-based
// component — view/edit with the UIUX-G dirty-guard discard confirm (cancel
// edit while dirty asks through confirmDialog; the exposed confirmDiscard rides
// the shell's route-level guard), the §9.4 g shard select state writing
// system_requirement_id into the save body (0/omitted = legacy full), and the
// B5 shard version badge list read from the latest B5 node's OutputJSON.plans
// (label resolution through ctx.sysreqs, SR{id} fallback, legacy wording).
import { describe, expect, it, vi, beforeEach } from 'vitest'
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
// MarkdownEditor stub (ruling #4): a v-model textarea — the draft tests keep driving
// planDraft through setValue exactly as with the former textarea
vi.mock('../../../../ui/MarkdownEditor.vue', () => ({
  default: {
    name: 'MarkdownEditor',
    props: { modelValue: { type: String, default: '' }, placeholder: String, minHeight: String, toolbar: Array },
    emits: ['update:modelValue'],
    template: '<textarea class="textarea textarea-bordered w-full font-mono text-xs" :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)"></textarea>',
  },
}))

import PlanTab from '../PlanTab.vue'
import { api } from '../../../../api/http'
import { toast, confirmDialog } from '../../../../ui/feedback'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

// ctx fixture: the field set PlanTab injects (planShards reads runs/nodes; savePlan rides fid).
function mountTab(f: {
  plan?: string
  sysreqs?: any[]
  runs?: any[]
  nodes?: Record<number, any[]>
  canWrite?: boolean
} = {}) {
  const fid = computed(() => '7')
  const artifacts = ref<any>({ plan: f.plan ?? '# 既有 plan v1' })
  const sysreqs = ref<any[]>(f.sysreqs ?? [])
  const runs = ref<any[]>(f.runs ?? [])
  const nodes = ref<Record<number, any[]>>(f.nodes ?? {})
  const canWrite = computed(() => f.canWrite ?? true)
  const load = vi.fn()
  const ctx = { fid, artifacts, sysreqs, runs, nodes, canWrite, load, draftDirty: { spec: false, plan: false } } as unknown as FeatureDetailCtx
  const w = mount(PlanTab, { global: { plugins: [i18n], provide: { [FeatureDetailKey as symbol]: ctx } } })
  return { w, load }
}

const SYSREQS = [
  { id: 11, repo_id: 101, repo_name: 'core-banking', title: '余额查询-分片' },
]
const B5_RUNS = [{ id: 5, status: 'done' }, { id: 6, status: 'done' }]
// run 5's B5 carries invalid JSON + a non-B5 node: the scan skips it and lands on run 6's B5
const B5_NODES = {
  5: [{ node_id: 'B5', output_json: 'not-json' }, { node_id: 'B4', output_json: '{}' }],
  6: [{ node_id: 'B5', output_json: JSON.stringify({ plans: [{ system_requirement_id: 0, plan_version: 7 }] }) }],
}

beforeEach(() => {
  vi.clearAllMocks()
  ;(confirmDialog as ReturnType<typeof vi.fn>).mockReset()
  ;(confirmDialog as ReturnType<typeof vi.fn>).mockResolvedValue(true)
})

describe('PlanTab', () => {
  it('view mode: pre shows artifacts.plan; empty plan falls back to the empty placeholder', () => {
    const has = mountTab()
    expect(has.w.find('pre').text()).toBe('# 既有 plan v1')
    const empty = mountTab({ plan: '' })
    expect(empty.w.find('pre').text()).toBe('（暂无）')
  })

  it('edit → save: draft starts from artifacts.plan, the default shard rides the body, toast + reload', async () => {
    const { w, load } = mountTab({ sysreqs: SYSREQS })
    await w.vm.editPlan()
    expect(w.find('textarea').exists()).toBe(true)
    expect((w.find('textarea').element as HTMLTextAreaElement).value).toBe('# 既有 plan v1')
    await w.find('textarea').setValue('# 修订后的 plan')
    ;(api.put as ReturnType<typeof vi.fn>).mockResolvedValueOnce({ data: { version: 2 } })
    await w.vm.savePlan()
    await flushPromises()
    expect(api.put).toHaveBeenCalledWith('/features/7/plan', { content: '# 修订后的 plan', system_requirement_id: 11 })
    expect(toast).toHaveBeenCalledWith('Plan v2 已保存', 'success')
    expect(w.vm.editingPlan).toBe(false)
    expect(load).toHaveBeenCalledTimes(1)
    expect(w.find('pre').exists()).toBe(true) // back to view mode
  })

  it('shard select writes system_requirement_id: planShardSR=11 rides the save body (§9.4 g)', async () => {
    const { w } = mountTab()
    w.vm.planShardSR = 11
    await w.vm.editPlan()
    await w.find('textarea').setValue('# 分片 plan')
    ;(api.put as ReturnType<typeof vi.fn>).mockResolvedValueOnce({ data: { version: 1 } })
    await w.vm.savePlan()
    await flushPromises()
    expect(api.put).toHaveBeenCalledWith('/features/7/plan', { content: '# 分片 plan', system_requirement_id: 11 })
  })

  it('save error: toast the error, editing stays on with the draft intact', async () => {
    const { w, load } = mountTab({ sysreqs: SYSREQS })
    await w.vm.editPlan()
    await w.find('textarea').setValue('# 会失败的 plan')
    ;(api.put as ReturnType<typeof vi.fn>).mockRejectedValueOnce({ message: 'boom' })
    await w.vm.savePlan()
    await flushPromises()
    expect(toast).toHaveBeenCalledWith('boom', 'error')
    expect(w.vm.editingPlan).toBe(true)
    expect((w.find('textarea').element as HTMLTextAreaElement).value).toBe('# 会失败的 plan')
    expect(load).not.toHaveBeenCalled()
  })

  it('dirty discard guard: cancel-edit while dirty asks; declining keeps the editor, accepting exits', async () => {
    const { w } = mountTab()
    await w.vm.editPlan()
    await w.find('textarea').setValue('# 改动未保存')
    ;(confirmDialog as ReturnType<typeof vi.fn>).mockResolvedValueOnce(false)
    await w.vm.editPlan() // the toolbar cancel/edit toggle
    await flushPromises()
    expect(confirmDialog).toHaveBeenCalledTimes(1)
    expect(w.vm.editingPlan).toBe(true)
    expect((w.find('textarea').element as HTMLTextAreaElement).value).toBe('# 改动未保存')

    await w.vm.editPlan() // confirm resolves true → discard
    await flushPromises()
    expect(w.vm.editingPlan).toBe(false)
    expect(w.find('pre').exists()).toBe(true)
  })

  it('exposed confirmDiscard (route-guard path): clean resolves true without asking; dirty asks and honors the answer', async () => {
    const { w } = mountTab()
    expect(await w.vm.confirmDiscard()).toBe(true)
    expect(confirmDialog).not.toHaveBeenCalled()

    await w.vm.editPlan()
    await w.find('textarea').setValue('# 离开前未保存')
    ;(confirmDialog as ReturnType<typeof vi.fn>).mockResolvedValueOnce(false)
    expect(await w.vm.confirmDiscard()).toBe(false)
    expect(confirmDialog).toHaveBeenCalledTimes(1)
  })

  it('B5 shard badge list: labels resolve through sysreqs and fall back to SR{id}; invalid JSON is skipped', () => {
    const { w } = mountTab({
      plan: '# plan',
      sysreqs: SYSREQS,
      runs: B5_RUNS,
      nodes: {
        ...B5_NODES,
        5: [{ node_id: 'B5', output_json: JSON.stringify({ plans: [
          { system_requirement_id: 11, plan_version: 2 },
          { system_requirement_id: 99, plan_version: 4 },
        ] }) }],
      },
    })
    const badges = w.findAll('.badge.font-mono')
    expect(badges.map((b) => b.text())).toEqual([
      'core-banking · 余额查询-分片 plan v2',
      'SR99 plan v4',
    ])
    // invalid B5 JSON on the first run is skipped; the scan lands on the next run's B5
    const later = mountTab({ plan: '# plan', runs: B5_RUNS, nodes: B5_NODES })
    expect(later.w.findAll('.badge.font-mono').map((b) => b.text())).toEqual(['SR0 plan v7'])
  })

  it('canWrite=false: editPlan is a no-op (the toolbar entry stays inert)', async () => {
    const { w } = mountTab({ canWrite: false })
    await w.vm.editPlan()
    expect(w.vm.editingPlan).toBe(false)
    expect(w.find('textarea').exists()).toBe(false)
  })
})
