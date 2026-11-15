// @vitest-environment jsdom
// CasesTab.spec.ts (batch3 task E step 4): the cases tab as an inject-based tab —
// rows from ctx.artifacts.test_cases, the inline result select disabled state
// riding ctx.canTestCase (plus the edit button's denied title), result changes
// calling updateTestCaseResult (api.put /test-cases/:id), and the TestCaseDialog
// child's saved → ctx.load(). The dialog itself is stubbed at the mount boundary
// (open/caseId/presetFeatureId observed via attrs; close/saved emitted via buttons).
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { computed, defineComponent, h, ref } from 'vue'
import { createI18n } from 'vue-i18n'
import zh from '../../../../i18n/zh-CN'
import { FeatureDetailKey, type FeatureDetailCtx } from '../../useFeatureDetail'

vi.mock('../../../../api/http', () => ({
  api: { get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))
vi.mock('../../../../ui/feedback', () => ({ toast: vi.fn() }))

import CasesTab from '../CasesTab.vue'
import { api } from '../../../../api/http'
import { toast } from '../../../../ui/feedback'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

// TestCaseDialog boundary stub: mirrors the real prop surface the tab binds
// (open / caseId / presetFeatureId) and lets tests emit close/saved.
const TestCaseDialogStub = defineComponent({
  name: 'TestCaseDialog',
  props: { open: Boolean, caseId: { type: Number, default: null }, presetFeatureId: { type: Number, default: null } },
  emits: ['close', 'saved'],
  setup(props, { emit }) {
    return () =>
      h('div', { class: 'tcd-stub', 'data-open': String(props.open), 'data-case-id': String(props.caseId) }, [
        h('button', { class: 'tcd-close', onClick: () => emit('close') }, 'close'),
        h('button', { class: 'tcd-saved', onClick: () => emit('saved') }, 'saved'),
      ])
  },
})

const CASES = [
  { id: 12, title: '余额查询-正常路径', result: 'pass' },
  { id: 13, title: '余额查询-账户冻结', result: '' },
]

function mountTab(opts?: { canTestCase?: boolean }) {
  const artifacts = ref<any>({ test_cases: CASES.map((c) => ({ ...c })) })
  const canTestCase = computed(() => opts?.canTestCase ?? true)
  const load = vi.fn()
  const ctx = { fid: computed(() => '7'), artifacts, canTestCase, caseDeniedText: '无用例写权限', load } as unknown as FeatureDetailCtx
  const w = mount(CasesTab, {
    global: { plugins: [i18n], provide: { [FeatureDetailKey as symbol]: ctx }, stubs: { TestCaseDialog: TestCaseDialogStub } },
  })
  return { w, load }
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('CasesTab', () => {
  it('rows: renders each test case with its title and the three result options', () => {
    const { w } = mountTab()
    const rows = w.findAll('tbody tr')
    expect(rows).toHaveLength(2)
    expect(rows[0].text()).toContain('余额查询-正常路径')
    expect(rows[1].text()).toContain('余额查询-账户冻结')
    const options = rows[0].findAll('option')
    expect(options.map((o) => o.text())).toEqual(['未执行', '通过', '失败'])
  })

  it('result select disabled state rides ctx.canTestCase: disabled + denied title when denied, enabled when allowed', () => {
    const denied = mountTab({ canTestCase: false }).w
    const deniedSelect = denied.find('select')
    expect(deniedSelect.attributes('disabled')).toBeDefined()
    const deniedBtn = denied.findAll('tbody button').find((b) => b.text() === '编辑')!
    expect(deniedBtn.attributes('aria-disabled')).toBe('true')
    expect(deniedBtn.classes()).toContain('btn-disabled')
    expect(deniedBtn.attributes('title')).toBe('无用例写权限')

    const allowed = mountTab({ canTestCase: true }).w
    expect(allowed.find('select').attributes('disabled')).toBeUndefined()
    expect(allowed.findAll('tbody button').find((b) => b.text() === '编辑')!.classes()).not.toContain('btn-disabled')
  })

  it('result change: v-model writes the row then updateTestCaseResult fires api.put /test-cases/:id with it', async () => {
    const { w, load } = mountTab()
    const select = w.findAll('select')[1] // row 2 (result '') → set to fail
    await select.setValue('fail')
    await flushPromises()
    expect(api.put).toHaveBeenCalledWith('/test-cases/13', { id: 13, title: '余额查询-账户冻结', result: 'fail' })
    expect(toast).toHaveBeenCalledWith('已保存', 'success')
    // a result save must not reload the whole page (only the dialog's saved does)
    expect(load).not.toHaveBeenCalled()
  })

  it('dialog: edit click opens the stub on that case; saved → ctx.load() and dialog closes', async () => {
    const { w, load } = mountTab()
    const stub = w.find('.tcd-stub')
    expect(stub.attributes('data-open')).toBe('false')
    await w.findAll('tbody button').find((b) => b.text() === '编辑')!.trigger('click')
    expect(stub.attributes('data-open')).toBe('true')
    expect(stub.attributes('data-case-id')).toBe('12')

    await w.find('.tcd-saved').trigger('click')
    expect(load).toHaveBeenCalledTimes(1)
    expect(stub.attributes('data-open')).toBe('false')

    await w.find('.tcd-close').trigger('click')
    expect(stub.attributes('data-open')).toBe('false')
    expect(load).toHaveBeenCalledTimes(1) // close alone never reloads
  })

  it('exposed openCreate: opens the create dialog unguarded — the denied gate is the shell toolbar DeniedButton (disabled-semantics matrix)', async () => {
    const allowed = mountTab({ canTestCase: true })
    await (allowed.w.vm as any).openCreate()
    expect(allowed.w.find('.tcd-stub').attributes('data-open')).toBe('true')
    expect(allowed.w.find('.tcd-stub').attributes('data-case-id')).toBe('null')

    // openCreate carries no canTestCase guard anymore: its only caller is the shell
    // toolbar's DeniedButton (aria-disabled + toast interception). The tab-side
    // expression is the row edit button — denied activation never opens the dialog.
    const denied = mountTab({ canTestCase: false })
    const deniedEdit = denied.w.findAll('tbody button').find((b) => b.text() === '编辑')!
    expect(deniedEdit.attributes('aria-disabled')).toBe('true')
    await deniedEdit.trigger('click')
    expect(denied.w.find('.tcd-stub').attributes('data-open')).toBe('false')
  })
})
