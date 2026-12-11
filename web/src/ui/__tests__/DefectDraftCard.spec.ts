// @vitest-environment jsdom
// DefectDraftCard.spec.ts — evidence cards are real new-tab anchors; human gate
// emits confirm/reject only when the user holds defect:write.
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../i18n/zh-CN'
import DefectDraftCard from '../DefectDraftCard.vue'
import type { DefectDraft } from '../../api/defectDrafts'

vi.mock('../feedback', () => ({ toast: vi.fn(), confirmDialog: vi.fn() }))

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

const draft = (over: Partial<DefectDraft> = {}): DefectDraft => ({
  id: 3,
  review_run_id: 9,
  pipeline_id: 12,
  repo_id: 7,
  feature_id: 4,
  base_sha: 'aaaaaaaaaaaa',
  head_sha: 'bbbbbbbbbbbb',
  title: '并发写竞争',
  severity: 'blocker',
  description: '两个 goroutine 同时写同一份 map。',
  evidence: JSON.stringify([
    { file_line: 'internal/agent/woca.go:125', rule_id: 'llm:race', snippet: 'missing mu.Lock()' },
    { file_line: 'internal/store/x.go:8', rule_id: 'gosec:G1', snippet: 'unsafe deref' },
  ]),
  status: 'draft',
  confirmed_by: '',
  defect_id: 0,
  created_at: '',
  updated_at: '',
  ...over,
})

function render(over: Partial<DefectDraft> = {}, links: (string | null)[] = ['/a', '/b'], canDecide = true) {
  return mount(DefectDraftCard, {
    props: { draft: draft(over), links, canDecide },
    global: { plugins: [i18n] },
  })
}

beforeEach(() => vi.clearAllMocks())

describe('DefectDraftCard', () => {
  it('renders one new-tab anchor per evidence item', () => {
    const w = render()
    const links = w.findAll('[data-testid="evidence-link"]')
    expect(links).toHaveLength(2)
    expect(links[0].attributes('href')).toBe('/a')
    expect(links[0].attributes('target')).toBe('_blank')
    expect(links[0].attributes('rel')).toBe('noopener noreferrer')
    expect(w.text()).toContain('internal/agent/woca.go:125')
    expect(w.text()).toContain('llm:race')
    expect(w.text()).toContain('missing mu.Lock()')
  })

  it('renders a non-clickable card when the repo key is unresolved', () => {
    const w = render({}, [null, null])
    expect(w.findAll('[data-testid="evidence-link"]')).toHaveLength(0)
    const plain = w.findAll('[data-testid="evidence-plain"]')
    expect(plain).toHaveLength(2)
    expect(plain[0].attributes('href')).toBeUndefined()
    expect(w.text()).toContain('代码库不可解析')
  })

  it('shows an empty-evidence warning for malformed JSON', () => {
    const w = render({ evidence: '{not json' }, [])
    expect(w.text()).toContain('这条草稿没有可用证据')
  })

  it('emits confirm and reject for an authorized user on a draft', async () => {
    const w = render()
    const buttons = w.findAll('button')
    await buttons[buttons.length - 2].trigger('click') // reject
    await buttons[buttons.length - 1].trigger('click') // confirm
    expect(w.emitted('reject')?.[0]).toEqual([3])
    expect(w.emitted('confirm')?.[0]).toEqual([3])
  })

  it('does not emit decisions for a denied user', async () => {
    const w = render({}, ['/a', '/b'], false)
    const buttons = w.findAll('button')
    await buttons[buttons.length - 1].trigger('click')
    expect(w.emitted('confirm')).toBeUndefined()
  })

  it('hides decision buttons once the draft is confirmed', () => {
    const w = render({ status: 'confirmed', confirmed_by: 'alice', defect_id: 42 })
    expect(w.text()).toContain('由 alice 确认')
    expect(w.text()).toContain('#42')
    expect(w.findAll('button')).toHaveLength(0)
  })
})
