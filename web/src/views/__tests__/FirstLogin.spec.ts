// @vitest-environment jsdom
// FirstLogin.spec.ts: forced first-login credential setup page (onboarding UI spec §4.6)
// — rule precheck gates submit, mismatch shows inline, success calls the store action.
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '../../i18n/zh-CN'

vi.mock('../../api/http', () => ({
  api: { post: vi.fn(), get: vi.fn() },
  errMsg: vi.fn(() => 'api error text'),
}))
vi.mock('vue-router', () => ({ useRouter: () => ({ push: vi.fn() }) }))
// fetchMe dynamically imports the router for its compensating redirect; the
// real module tree is unnecessary here.
vi.mock('../../router', () => ({
  default: { currentRoute: { value: { path: '/' } }, replace: vi.fn() },
}))

import FirstLogin from '../FirstLogin.vue'
import { useAuth } from '../../stores/auth'
import { api } from '../../api/http'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

function mountPage() {
  // User state must exist before mount: the page prefills name at setup time.
  const pinia = createPinia()
  setActivePinia(pinia)
  const auth = useAuth()
  auth.user = { id: 1, name: 'Dev', credential_state: 'init' }
  return mount(FirstLogin, { global: { plugins: [i18n, pinia] } })
}

beforeEach(() => {
  vi.clearAllMocks()
  localStorage.setItem('sentia_token', 'tok')
})

describe('FirstLogin page', () => {
  it('renders the forced-setup page with prefilled display name', () => {
    const w = mountPage()
    expect(w.find('[data-testid="firstlogin-page"]').exists()).toBe(true)
    expect((w.find('[data-testid="firstlogin-name-input"]').element as HTMLInputElement).value).toBe('Dev')
  })

  it('disables submit until name, 8-char password and matching confirm are present', async () => {
    const w = mountPage()
    useAuth().user = { id: 1, name: 'Dev', credential_state: 'init' }
    const name = w.find('[data-testid="firstlogin-name-input"]')
    const pw = w.find('[data-testid="firstlogin-password-input"]')
    const cf = w.find('[data-testid="firstlogin-confirm-input"]')
    const submit = w.find('[data-testid="firstlogin-submit"]')

    await name.setValue('Real Name')
    expect((submit.element as HTMLButtonElement).disabled).toBe(true)

    await pw.setValue('Short1')
    expect((submit.element as HTMLButtonElement).disabled).toBe(true)

    await pw.setValue('NewPassw0rd')
    expect((submit.element as HTMLButtonElement).disabled).toBe(true) // confirm still empty

    await cf.setValue('NewPassw0rd')
    expect((submit.element as HTMLButtonElement).disabled).toBe(false)
  })

  it('shows the mismatch error when confirm differs', async () => {
    const w = mountPage()
    useAuth().user = { id: 1, name: 'Dev', credential_state: 'init' }
    await w.find('[data-testid="firstlogin-name-input"]').setValue('Real Name')
    await w.find('[data-testid="firstlogin-password-input"]').setValue('NewPassw0rd')
    await w.find('[data-testid="firstlogin-confirm-input"]').setValue('Different1')
    expect(w.find('[data-testid="firstlogin-error"]').text()).toContain('两次输入的密码不一致')
  })

  it('submits via completeFirstLogin and toasts on success', async () => {
    ;(api.post as ReturnType<typeof vi.fn>).mockResolvedValue({ data: { ok: true } })
    const w = mountPage()
    const auth = useAuth()
    auth.user = { id: 1, name: 'Dev', credential_state: 'init' }
    const spy = vi.spyOn(auth, 'completeFirstLogin')
    await w.find('[data-testid="firstlogin-name-input"]').setValue('Real Name')
    await w.find('[data-testid="firstlogin-password-input"]').setValue('NewPassw0rd')
    await w.find('[data-testid="firstlogin-confirm-input"]').setValue('NewPassw0rd')
    await w.find('[data-testid="firstlogin-submit"]').trigger('submit')
    await flushPromises()
    expect(spy).toHaveBeenCalledWith('Real Name', 'NewPassw0rd')
  })

  it('hard refresh: loads the session on mount and prefills the display name', async () => {
    // Deep-link/hard-refresh case (review I2): pinia starts empty; the page
    // must call fetchMe itself before prefilling.
    const { api } = await import('../../api/http')
    ;(api.get as ReturnType<typeof vi.fn>).mockImplementation((path: string) => {
      if (path === '/auth/me') {
        return Promise.resolve({
          data: { user: { id: 1, name: 'Refreshed Dev', credential_state: 'init' }, groups: [], first_run: false },
        })
      }
      return Promise.resolve({ data: [] })
    })
    localStorage.setItem('sentia_token', 'tok')
    const pinia = createPinia()
    const w = mount(FirstLogin, { global: { plugins: [i18n, pinia] } })
    await flushPromises()
    expect((w.find('[data-testid="firstlogin-name-input"]').element as HTMLInputElement).value).toBe('Refreshed Dev')
  })

  it('surfaces the API error line on failure', async () => {
    ;(api.post as ReturnType<typeof vi.fn>).mockRejectedValue({ code: 'USER_PASSWORD_TOO_WEAK' })
    const w = mountPage()
    useAuth().user = { id: 1, name: 'Dev', credential_state: 'init' }
    await w.find('[data-testid="firstlogin-name-input"]').setValue('Real Name')
    await w.find('[data-testid="firstlogin-password-input"]').setValue('NewPassw0rd')
    await w.find('[data-testid="firstlogin-confirm-input"]').setValue('NewPassw0rd')
    await w.find('[data-testid="firstlogin-submit"]').trigger('submit')
    await flushPromises()
    expect(w.find('[data-testid="firstlogin-error"]').text()).toContain('api error text')
    // M10: length already passes, so the rejection points at the
    // same-as-initial rule — that rule line lights up
    const diff = w.find('[data-testid="firstlogin-rule-diff"]')
    expect(diff.classes()).toContain('text-error')
    expect(diff.text()).toContain('不能与初始密码相同')
  })
})
