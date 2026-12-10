// @vitest-environment jsdom
// AgentExecutorCard: system default (Settings → General) and per-project
// override (ProjectDetail) for the coding executor.
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'

vi.mock('../../../api/http', () => ({
  api: { get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.message || 'api error'),
}))
vi.mock('../../../ui/feedback', () => ({ toast: vi.fn() }))

import { api } from '../../../api/http'
import { toast } from '../../../ui/feedback'
import AgentExecutorCard from '../AgentExecutorCard.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>
const apiPut = api.put as unknown as ReturnType<typeof vi.fn>

const systemView = {
  value: 'woca',
  default: 'woca',
  options: ['woca', 'claude'],
  can_edit: true,
}
const projectView = {
  system: 'woca',
  value: '',
  effective: 'woca',
  source: 'system',
  options: ['woca', 'claude'],
  can_edit: true,
}

type CardProps = { scope: 'system' | 'project'; projectId?: number }

function mountCard(props: CardProps, view: Record<string, unknown>) {
  apiGet.mockResolvedValue({ data: view })
  apiPut.mockResolvedValue({ data: { ok: true } })
  return mount(AgentExecutorCard, {
    props,
    global: { plugins: [i18n] },
  })
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('AgentExecutorCard — system scope', () => {
  it('loads the system default and saves a new engine', async () => {
    const w = mountCard({ scope: 'system' }, systemView)
    await flushPromises()

    expect(apiGet).toHaveBeenCalledWith('/agent/executor')
    const select = w.find('[data-testid="agent-executor-select"]')
    expect((select.element as HTMLSelectElement).value).toBe('woca')
    expect(w.find('[data-testid="agent-executor-save"]').exists()).toBe(true)

    await select.setValue('claude')
    await w.find('[data-testid="agent-executor-save"]').trigger('click')
    await flushPromises()

    expect(apiPut).toHaveBeenCalledWith('/agent/executor', { value: 'claude' })
    expect(toast).toHaveBeenCalledWith('已保存', 'success')
    w.unmount()
  })

  it('is read-only when the server denies editing', async () => {
    const w = mountCard({ scope: 'system' }, { ...systemView, can_edit: false })
    await flushPromises()

    expect(w.find('[data-testid="agent-executor-save"]').exists()).toBe(false)
    expect(w.find('[data-testid="agent-executor-readonly"]').exists()).toBe(true)
    expect((w.find('[data-testid="agent-executor-select"]').element as HTMLSelectElement).disabled).toBe(true)
    w.unmount()
  })

  it('surfaces a load failure', async () => {
    apiGet.mockRejectedValue(new Error('boom'))
    const w = mount(AgentExecutorCard, {
      props: { scope: 'system' },
      global: { plugins: [i18n] },
    })
    await flushPromises()
    expect(w.find('[data-testid="agent-executor-load-error"]').text()).toContain('boom')
    w.unmount()
  })

  it('shows an error toast when the PUT fails', async () => {
    apiGet.mockResolvedValue({ data: systemView })
    apiPut.mockRejectedValue(new Error('denied'))
    const w = mount(AgentExecutorCard, {
      props: { scope: 'system' },
      global: { plugins: [i18n] },
    })
    await flushPromises()
    await w.find('[data-testid="agent-executor-select"]').setValue('claude')
    await w.find('[data-testid="agent-executor-save"]').trigger('click')
    await flushPromises()
    expect(toast).toHaveBeenCalledWith('denied', 'error')
    w.unmount()
  })
})

describe('AgentExecutorCard — project scope', () => {
  it('shows system/effective values and saves an override', async () => {
    const w = mountCard({ scope: 'project', projectId: 7 }, projectView)
    await flushPromises()

    expect(apiGet).toHaveBeenCalledWith('/projects/7/agent-executor')
    expect(w.find('[data-testid="agent-executor-system-value"]').text()).toContain('woca')
    expect(w.find('[data-testid="agent-executor-effective"]').text()).toContain('woca')
    expect(w.find('[data-testid="agent-executor-source"]').text()).toContain('系统设置')
    // The empty option means "follow the system default".
    const opts = w.findAll('[data-testid="agent-executor-select"] option')
    expect(opts[0].element.getAttribute('value')).toBe('')
    expect((w.find('[data-testid="agent-executor-select"]').element as HTMLSelectElement).value).toBe('')

    await w.find('[data-testid="agent-executor-select"]').setValue('claude')
    await w.find('[data-testid="agent-executor-save"]').trigger('click')
    await flushPromises()
    expect(apiPut).toHaveBeenCalledWith('/projects/7/agent-executor', { value: 'claude' })
    w.unmount()
  })

  it('clears the override by saving an empty value', async () => {
    const w = mountCard({ scope: 'project', projectId: 7 }, {
      ...projectView, value: 'claude', effective: 'claude', source: 'project',
    })
    await flushPromises()
    await w.find('[data-testid="agent-executor-select"]').setValue('')
    await w.find('[data-testid="agent-executor-save"]').trigger('click')
    await flushPromises()
    expect(apiPut).toHaveBeenCalledWith('/projects/7/agent-executor', { value: '' })
    w.unmount()
  })

  it('asks for a project before loading', async () => {
    const w = mount(AgentExecutorCard, {
      props: { scope: 'project', projectId: 0 },
      global: { plugins: [i18n] },
    })
    await flushPromises()
    expect(apiGet).not.toHaveBeenCalled()
    expect(w.find('[data-testid="agent-executor-load-error"]').text()).toContain('请先选择项目')
    w.unmount()
  })
})
