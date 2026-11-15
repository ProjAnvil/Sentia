// @vitest-environment jsdom
// FeatureDetail.spec.ts (knowledge-archive T8 smoke): the records tab exists in the B1 tablist
// with fd.tabRecords resolved (delivery-archive label, not the raw key), switching renders the T7 ArchiveTab
// (self-fetching /features/:id/records), and a card click opens the T8 record modal with lazy
// full content. Heavy tab interactions stay in e2e; api/http is mocked (T7 pattern) so the real
// featureRecords module still runs. The dialog shim mirrors ArchiveRecordModal.spec.ts (jsdom
// ships no dialog.showModal).
import { describe, expect, it, vi, beforeEach, beforeAll } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import { defineComponent, h } from 'vue'
import zh from '../../i18n/zh-CN'

vi.mock('../../api/http', () => ({
  api: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))
vi.mock('vue-router', () => ({
  useRoute: () => ({ params: { id: '7' }, query: {} }),
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
  // Route-level dirty guard (UIUX-G closeout) registers through this hook in setup
  onBeforeRouteLeave: () => {},
}))

import FeatureDetail from '../FeatureDetail.vue'
import { api } from '../../api/http'
import { useAuth } from '../../stores/auth'

beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

const LIST_RECORD = {
  id: 2,
  source_type: 'frozen_spec',
  title: '对公账户余额查询 spec 冻结 v2',
  created_at: '2026-11-11 10:00',
  indexed_at: '2026-11-11 10:05',
}
const DETAIL = { ...LIST_RECORD, content: '# 对公账户余额查询 spec v2\n\n全文正文。' }

beforeEach(() => {
  vi.clearAllMocks()
  ;(api.get as ReturnType<typeof vi.fn>).mockImplementation((path: string) => {
    if (path === '/features/7')
      return Promise.resolve({
        data: { id: 7, title: '对公账户余额查询', state: 'draft', project_id: 1, project_name: '核心系统', iteration_id: 0, description: '描述' },
      })
    if (path === '/features/7/records') return Promise.resolve({ data: { records: [LIST_RECORD] } })
    if (path === '/features/7/records/2') return Promise.resolve({ data: DETAIL })
    // runs/requirements/artifacts/specs/repos/system-requirements/sprints fallback
    return Promise.resolve({ data: [] })
  })
})

// vue-router is module-mocked, so <router-link> would stay unresolved (render-function stub,
// no template compiler needed)
const RouterLinkStub = defineComponent({
  name: 'RouterLink',
  props: { to: [String, Object] },
  setup(_, { slots }) {
    return () => h('a', {}, slots.default?.())
  },
})

function mountDetail() {
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuth().user = { id: 1, is_admin: true } // can() passes; write affordances enabled
  return mount(FeatureDetail, {
    global: { plugins: [i18n, pinia], components: { RouterLink: RouterLinkStub } },
  })
}

function recordsTab(w: ReturnType<typeof mountDetail>) {
  return w.findAll('[role="tab"]').find((b) => b.text() === '交付档案')
}

describe('FeatureDetail records tab (T8 smoke)', () => {
  it('tablist carries the records tab with fd.tabRecords resolved', async () => {
    const w = mountDetail()
    await flushPromises()
    const tab = recordsTab(w)
    expect(tab).toBeDefined()
    expect(tab!.attributes('role')).toBe('tab')
    // i18n resolution smoke: the zh dictionary value, never the raw key
    expect(tab!.text()).not.toContain('fd.tabRecords')
  })

  it('switching to records renders ArchiveTab; card click opens the record modal with content', async () => {
    const w = mountDetail()
    await flushPromises()
    await recordsTab(w)!.trigger('click')
    await flushPromises()
    expect(w.find('[data-testid="archive-tab"]').exists()).toBe(true)
    expect(api.get).toHaveBeenCalledWith('/features/7/records', { _silent: true })

    await w.find('[data-testid="archive-record-2"]').trigger('click')
    await flushPromises()
    expect(api.get).toHaveBeenCalledWith('/features/7/records/2', { _silent: true })
    expect(w.find('[data-testid="archive-record-content"]').element.textContent).toBe(DETAIL.content)
  })
})
