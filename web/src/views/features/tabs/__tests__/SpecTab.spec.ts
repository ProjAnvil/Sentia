// @vitest-environment jsdom
// SpecTab.spec.ts (batch3 task E step 9): the spec tab as an inject-based
// component — it only consumes the ctx's group view state (specGroupSR /
// specViewVer / specView / groupVersions / syncSpecView; the deep-link
// consumption stays in useFeatureDetail). Covers: the §9.4 group switch going
// through the UIUX-G dirty guard before cancelling editing and re-landing the
// view via syncSpecView; the A2 compare defaults (base=second-newest,
// target=newest, in-group) with the DiffView rendering and the ⇄ swap; version
// switching writing specView through the ctx ref; the shard-era save body
// (system_requirement_id only for shard groups); and the draft source
// (specView falling back to artifacts.spec).
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { computed, nextTick, ref } from 'vue'
import { createI18n } from 'vue-i18n'
import zh from '../../../../i18n/zh-CN'
import { groupSpecVersions } from '../../../../ui/specGroups'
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
// specDraft through setValue exactly as with the former textarea
vi.mock('../../../../ui/MarkdownEditor.vue', () => ({
  default: {
    name: 'MarkdownEditor',
    props: { modelValue: { type: String, default: '' }, placeholder: String, minHeight: String, toolbar: Array },
    emits: ['update:modelValue'],
    template: '<textarea class="textarea textarea-bordered w-full font-mono text-xs" :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)"></textarea>',
  },
}))

import SpecTab from '../SpecTab.vue'
import { api } from '../../../../api/http'
import { toast, confirmDialog } from '../../../../ui/feedback'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

// ctx fixture: mirrors the ctx's spec-group machinery (the real groupSpecVersions
// pure function) so group switching behaves exactly as at the shell.
function mountTab(f: {
  specVersions?: any[]
  specGroupSR?: number
  artifacts?: any
  canWrite?: boolean
} = {}) {
  const fid = computed(() => '7')
  const artifacts = ref<any>(f.artifacts ?? { spec: 'artifact-legacy-fallback', spec_status: '' })
  const specVersions = ref<any[]>(f.specVersions ?? [
    { version: 2, content: 'shard-v2\nline CHANGED', status: 'reviewing', system_requirement_id: 3 },
    { version: 1, content: 'shard-v1\nline SAME', status: 'reviewing', system_requirement_id: 3 },
  ])
  const specGroups = computed(() => groupSpecVersions(specVersions.value))
  const specGroupSR = ref(f.specGroupSR ?? 3)
  const specGroup = computed(() => specGroups.value.find((g) => g.srId === specGroupSR.value) || null)
  const groupVersions = computed(() => specGroup.value?.versions || [])
  const specViewVer = ref<number | null>(null)
  const specView = ref('')
  // step 11: syncSpecView increments this tick; SpecTab watches it to reset its compare defaults
  const specViewSyncTick = ref(0)
  function syncSpecView() {
    const vs = groupVersions.value
    specViewVer.value = vs[0]?.version ?? null
    specView.value = vs[0]?.content ?? ''
    specViewSyncTick.value++
  }
  syncSpecView()
  const canWrite = computed(() => f.canWrite ?? true)
  const load = vi.fn()
  const ctx = {
    fid, artifacts, specGroupSR, specViewVer, specView, groupVersions, syncSpecView, specViewSyncTick, canWrite, load,
    draftDirty: { spec: false, plan: false },
  } as unknown as FeatureDetailCtx
  const w = mount(SpecTab, { global: { plugins: [i18n], provide: { [FeatureDetailKey as symbol]: ctx } } })
  return { w, load, ctx }
}

beforeEach(() => {
  vi.clearAllMocks()
  ;(confirmDialog as ReturnType<typeof vi.fn>).mockReset()
  ;(confirmDialog as ReturnType<typeof vi.fn>).mockResolvedValue(true)
})

describe('SpecTab', () => {
  it('view mode: pre shows the ctx-landed specView (newest of the group); final badge rides artifacts', () => {
    const { w } = mountTab()
    expect(w.find('pre').text()).toBe('shard-v2\nline CHANGED')
    expect(w.find('.badge.badge-info').exists()).toBe(false)
    const final = mountTab({ artifacts: { spec: 'x', spec_status: 'final' } })
    expect(final.w.find('.badge.badge-info').text()).toBe('spec 已定稿')
  })

  it('group switch: dirty draft is intercepted — declining keeps editing, accepting cancels and re-lands via syncSpecView', async () => {
    const { w, ctx } = mountTab({
      specVersions: [
        { version: 2, content: 'shard-v2', system_requirement_id: 3 },
        { version: 1, content: 'legacy-v1', system_requirement_id: 0 },
      ],
    })
    await w.vm.editSpec()
    await w.find('textarea').setValue('shard draft 改动')
    ;(confirmDialog as ReturnType<typeof vi.fn>).mockResolvedValueOnce(false)
    await w.vm.onSpecGroupChange()
    await flushPromises()
    expect(confirmDialog).toHaveBeenCalledTimes(1)
    expect(w.vm.editingSpec).toBe(true) // declined: the draft survives
    expect(ctx.specView.value).toBe('shard-v2') // view untouched

    ctx.specGroupSR.value = 0 // switch to the legacy group, then accept the discard
    await w.vm.onSpecGroupChange()
    await flushPromises()
    expect(w.vm.editingSpec).toBe(false)
    expect(ctx.specView.value).toBe('legacy-v1') // syncSpecView lands the new group's newest
    expect(w.find('pre').text()).toBe('legacy-v1')
  })

  it('compare defaults: base=second-newest, target=newest (in-group); DiffView renders the line diff; ⇄ swaps', async () => {
    const { w } = mountTab()
    await w.vm.toggleCompare()
    expect(w.vm.compareMode).toBe(true)
    const selects = w.findAll('select')
    expect((selects[0].element as HTMLSelectElement).value).toBe('1') // diffBase aria = compare-base version
    expect((selects[1].element as HTMLSelectElement).value).toBe('2') // diffTarget
    // DiffView rows: shard-v1→shard-v2 renders del + add
    expect(w.text()).toContain('shard-v2')
    expect(w.text()).toContain('shard-v1')
    expect(w.findAll('.text-success').length).toBeGreaterThan(0) // added line
    expect(w.findAll('.text-error').length).toBeGreaterThan(0) // removed line

    // the ⇄ swap button lives inside the compare block (not the shell toolbar)
    await w.findAll('button').find((b) => b.text() === '⇄ 交换')!.trigger('click')
    expect((selects[0].element as HTMLSelectElement).value).toBe('2')
    expect((selects[1].element as HTMLSelectElement).value).toBe('1')
  })

  it('entering compare cancels a dirty draft through the guard; declining keeps the editor', async () => {
    const { w } = mountTab()
    await w.vm.editSpec()
    await w.find('textarea').setValue('脏草稿')
    ;(confirmDialog as ReturnType<typeof vi.fn>).mockResolvedValueOnce(false)
    await w.vm.toggleCompare()
    await flushPromises()
    expect(w.vm.compareMode).toBe(false)
    expect(w.vm.editingSpec).toBe(true)

    await w.vm.toggleCompare() // accept
    await flushPromises()
    expect(w.vm.compareMode).toBe(true)
    expect(w.vm.editingSpec).toBe(false)
  })

  it('version switch: viewSpecVersion writes the selected version content through the ctx specView ref', async () => {
    const { w, ctx } = mountTab()
    ctx.specViewVer.value = 1
    await w.vm.viewSpecVersion()
    expect(ctx.specView.value).toBe('shard-v1\nline SAME')
    expect(w.find('pre').text()).toBe('shard-v1\nline SAME')
  })

  it('edit draft source: specView first, artifacts.spec fallback for empty views', async () => {
    const { w } = mountTab()
    await w.vm.editSpec()
    expect((w.find('textarea').element as HTMLTextAreaElement).value).toBe('shard-v2\nline CHANGED')
    await w.vm.editSpec() // clean toggle off
    const empty = mountTab({
      specVersions: [{ version: 1, content: '', system_requirement_id: 3 }],
      artifacts: { spec: 'artifact-legacy-fallback', spec_status: '' },
    })
    await empty.w.vm.editSpec()
    expect((empty.w.find('textarea').element as HTMLTextAreaElement).value).toBe('artifact-legacy-fallback')
  })

  it('save: shard group carries system_requirement_id; a groupless state blocks the save; toast + reload + back to view', async () => {
    const { w, load } = mountTab() // specGroupSR defaults to shard 3
    await w.vm.editSpec()
    await w.find('textarea').setValue('# 新 spec 内容')
    ;(api.put as ReturnType<typeof vi.fn>).mockResolvedValueOnce({ data: { version: 3 } })
    await w.vm.saveSpec()
    await flushPromises()
    expect(api.put).toHaveBeenCalledWith('/features/7/spec', { content: '# 新 spec 内容', system_requirement_id: 3 })
    expect(toast).toHaveBeenCalledWith('Spec v3 已保存', 'success')
    expect(w.vm.editingSpec).toBe(false)
    expect(load).toHaveBeenCalledTimes(1)

    // specs hang on shards only: without a shard selected the save is blocked outright, no PUT.
    ;(api.put as ReturnType<typeof vi.fn>).mockClear()
    const shardless = mountTab({ specGroupSR: 0, specVersions: [{ version: 1, content: 'v1', system_requirement_id: 1 }] })
    await shardless.w.vm.editSpec()
    await shardless.w.vm.saveSpec()
    await flushPromises()
    expect(api.put).not.toHaveBeenCalled()
    expect(toast).toHaveBeenCalledWith('请选择系统需求（spec 只挂系统需求）', 'error')
    expect(shardless.w.vm.editingSpec).toBe(true)
  })

  it('save error: toast the error, editing stays on', async () => {
    const { w, load } = mountTab()
    await w.vm.editSpec()
    ;(api.put as ReturnType<typeof vi.fn>).mockRejectedValueOnce({ message: 'boom' })
    await w.vm.saveSpec()
    await flushPromises()
    expect(toast).toHaveBeenCalledWith('boom', 'error')
    expect(w.vm.editingSpec).toBe(true)
    expect(load).not.toHaveBeenCalled()
  })

  it('exposed confirmDiscard (route-guard path): clean resolves true without asking; dirty honors the answer', async () => {
    const { w } = mountTab()
    expect(await w.vm.confirmDiscard()).toBe(true)
    expect(confirmDialog).not.toHaveBeenCalled()
    await w.vm.editSpec()
    await w.find('textarea').setValue('未保存草稿')
    ;(confirmDialog as ReturnType<typeof vi.fn>).mockResolvedValueOnce(false)
    expect(await w.vm.confirmDiscard()).toBe(false)
  })

  it('specViewSyncTick (the ctx direct connection): each syncSpecView landing resets the compare defaults', async () => {
    const { w, ctx } = mountTab()
    await w.vm.toggleCompare()
    // deliberately rotate away from the defaults via the ⇄ swap button
    await w.findAll('button').find((b) => b.text() === '⇄ 交换')!.trigger('click')
    ctx.syncSpecView() // bumps specViewSyncTick → the tab's watch resets the defaults
    await nextTick() // the select bindings re-render on the next flush
    expect(w.vm.compareMode).toBe(true)
    const selects = w.findAll('select')
    expect((selects[0].element as HTMLSelectElement).value).toBe('1')
    expect((selects[1].element as HTMLSelectElement).value).toBe('2')
  })

  it('canWrite=false: editSpec is a no-op', async () => {
    const { w } = mountTab({ canWrite: false })
    await w.vm.editSpec()
    expect(w.vm.editingSpec).toBe(false)
    expect(w.find('textarea').exists()).toBe(false)
  })
})
