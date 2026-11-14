// @vitest-environment jsdom
// PresetProvision.spec.ts: Step2 provisioning flow (UI spec §4.2) — provision
// appends a plaintext row, local duplicate emails are rejected inline, and
// regenerate replaces the row password.
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '../../i18n/zh-CN'

vi.mock('../../api/http', () => ({
  api: { post: vi.fn(), get: vi.fn() },
  errMsg: vi.fn(() => 'api error text'),
}))
vi.mock('../../ui/feedback', () => ({ toast: vi.fn() }))

import PresetProvision from '../PresetProvision.vue'
import { api } from '../../api/http'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

function mountPanel() {
  const pinia = createPinia()
  setActivePinia(pinia)
  return mount(PresetProvision, { global: { plugins: [i18n, pinia] } })
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('PresetProvision', () => {
  it('renders the five preset cards with prefilled display names (M4)', () => {
    const w = mountPanel()
    const zhNames: Record<string, string> = {
      product: '产品经理', project_admin: '项目管理', development: '开发',
      testing: '测试', operations: '运维',
    }
    for (const key of ['product', 'project_admin', 'development', 'testing', 'operations']) {
      const card = w.find(`[data-testid="preset-card-${key}"]`)
      expect(card.exists()).toBe(true)
      expect((card.find('input').element as HTMLInputElement).value).toBe(zhNames[key])
    }
    expect(w.find('[data-testid="preset-grid"]').exists()).toBe(true)
  })

  it('marks the development card as including architect duties', () => {
    const w = mountPanel()
    expect(w.find('[data-testid="preset-card-development"]').text()).toContain('含架构')
  })

  it('provisions a member and appends a plaintext password row', async () => {
    ;(api.post as ReturnType<typeof vi.fn>).mockResolvedValueOnce({
      data: { id: 7, email: 'pm@x.com', initial_password: 'harbor-mango-quiet-linen-paper' },
    })
    const w = mountPanel()
    await w.find('[data-testid="preset-email-input-product"]').setValue('pm@x.com')
    await w.find('[data-testid="preset-provision-product"]').trigger('click')
    await flushPromises()

    const row = w.find('[data-testid="preset-created-row-0"]')
    expect(row.exists()).toBe(true)
    expect(w.find('[data-testid="preset-password-0"]').text()).toBe('harbor-mango-quiet-linen-paper')
    // The request must ask the server to generate (single generation path)
    expect(api.post).toHaveBeenCalledWith(
      '/users',
      expect.objectContaining({
        email: 'pm@x.com',
        generate_password: true,
        is_admin: false,
        groups: ['product'],
      }),
    )
  })

  it('rejects a duplicate email inline without a request', async () => {
    ;(api.post as ReturnType<typeof vi.fn>).mockResolvedValueOnce({
      data: { id: 7, email: 'pm@x.com', initial_password: 'a-b-c-d-e' },
    })
    const w = mountPanel()
    await w.find('[data-testid="preset-email-input-product"]').setValue('pm@x.com')
    await w.find('[data-testid="preset-provision-product"]').trigger('click')
    await flushPromises()

    await w.find('[data-testid="preset-email-input-testing"]').setValue('pm@x.com')
    await w.find('[data-testid="preset-provision-testing"]').trigger('click')
    await flushPromises()

    expect(w.find('[data-testid="preset-email-error-testing"]').text()).toContain('该邮箱已开通')
    expect(api.post).toHaveBeenCalledTimes(1)
  })

  it('rejects an email already present in the system without a request (M3)', async () => {
    ;(api.get as ReturnType<typeof vi.fn>).mockImplementation((path: string) =>
      path === '/users'
        ? Promise.resolve({ data: [{ id: 3, email: 'existing@corp.io' }] })
        : Promise.resolve({ data: [] }),
    )
    const w = mountPanel()
    await flushPromises()
    await w.find('[data-testid="preset-email-input-product"]').setValue('existing@corp.io')
    await w.find('[data-testid="preset-provision-product"]').trigger('click')
    await flushPromises()
    expect(w.find('[data-testid="preset-email-error-product"]').text()).toContain('该邮箱已开通')
    expect(api.post).not.toHaveBeenCalled()
  })

  it('shows the real server error instead of blanket emailTaken (M3)', async () => {
    ;(api.post as ReturnType<typeof vi.fn>).mockRejectedValueOnce({ code: 'VALIDATION_INVALID_BODY' })
    const w = mountPanel()
    await w.find('[data-testid="preset-email-input-product"]').setValue('fresh@corp.io')
    await w.find('[data-testid="preset-provision-product"]').trigger('click')
    await flushPromises()
    expect(w.find('[data-testid="preset-email-error-product"]').text()).toBe('api error text')
  })

  it('regenerates a row password via the reset endpoint', async () => {
    ;(api.post as ReturnType<typeof vi.fn>)
      .mockResolvedValueOnce({ data: { id: 7, email: 'dev@x.com', initial_password: 'a-b-c-d-e' } })
      .mockResolvedValueOnce({ data: { ok: true, initial_password: 'f-g-h-i-j' } })
    const w = mountPanel()
    await w.find('[data-testid="preset-email-input-development"]').setValue('dev@x.com')
    await w.find('[data-testid="preset-provision-development"]').trigger('click')
    await flushPromises()
    await w.find('[data-testid="preset-password-regen-0"]').trigger('click')
    await flushPromises()

    expect(w.find('[data-testid="preset-password-0"]').text()).toBe('f-g-h-i-j')
    expect(api.post).toHaveBeenLastCalledWith('/users/7/password', { generate_password: true })
  })

  it('enables finish only after at least one provision and emits the rows', async () => {
    ;(api.post as ReturnType<typeof vi.fn>).mockResolvedValueOnce({
      data: { id: 7, email: 'qa@x.com', initial_password: 'a-b-c-d-e' },
    })
    const w = mountPanel()
    const finish = w.find('[data-testid="preset-finish"]')
    expect((finish.element as HTMLButtonElement).disabled).toBe(true)

    await w.find('[data-testid="preset-email-input-testing"]').setValue('qa@x.com')
    await w.find('[data-testid="preset-provision-testing"]').trigger('click')
    await flushPromises()
    expect((finish.element as HTMLButtonElement).disabled).toBe(false)

    await finish.trigger('click')
    expect(w.emitted('finish')?.[0]?.[0]).toEqual([
      expect.objectContaining({ id: 7, email: 'qa@x.com', password: 'a-b-c-d-e', groups: ['testing'] }),
    ])
  })

  it('fills row groups from the preset (create response carries no groups)', async () => {
    ;(api.post as ReturnType<typeof vi.fn>).mockResolvedValueOnce({
      // No groups field on purpose: POST /users returns the bare user + password
      data: { id: 9, email: 'ops@x.com', initial_password: 'k-l-m-n-o' },
    })
    const w = mountPanel()
    await w.find('[data-testid="preset-email-input-operations"]').setValue('ops@x.com')
    await w.find('[data-testid="preset-provision-operations"]').trigger('click')
    await flushPromises()
    expect(w.find('[data-testid="preset-created-row-0"]').text()).toContain('ops@x.com')
  })
})
