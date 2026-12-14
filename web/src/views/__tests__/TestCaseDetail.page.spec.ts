// @vitest-environment jsdom
import { describe, it, expect, vi, afterEach } from 'vitest'
import { mount, flushPromises, enableAutoUnmount } from '@vue/test-utils'
import { createMemoryHistory, createRouter, RouterView } from 'vue-router'
import { createPinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '../../i18n/zh-CN'
import appRouter from '../../router'
import { useAuth } from '../../stores/auth'
import { api } from '../../api/http'

vi.mock('../../api/http', () => ({
  api: { get: vi.fn(), put: vi.fn(), delete: vi.fn() },
  errMsg: (e: Error) => e.message,
}))
vi.mock('../../ui/feedback', () => ({ toast: vi.fn(), confirmDialog: vi.fn(async () => true) }))
enableAutoUnmount(afterEach)
afterEach(() => vi.resetAllMocks())

const row = {
  id: 4, key: 'TC0012', title: '余额查询', feature_id: 7, requirement_id: 3, system_requirement_id: 8,
  requirement_title: '账户查询', system_requirement_title: '账户服务', env_runtime: 'Java',
  preconditions: '已登录', steps: '选择账户\n查询余额', expected: '展示余额', result: '',
}

async function openPage(write = false) {
  const record = appRouter.options.routes.find(r => r.path === '/')!.children!
    .find(r => r.path.startsWith('test-cases/:'))
  expect(record).toBeDefined()
  const router = createRouter({ history: createMemoryHistory(), routes: [
    { ...record!, path: `/${record!.path}` },
    { path: '/test-cases', component: { template: '<div />' } },
  ] })
  const pinia = createPinia()
  const auth = useAuth(pinia)
  auth.user = { is_admin: false }
  auth.grantedActions = write ? ['testcase:write'] : []
  vi.mocked(api.get).mockImplementation(async url => ({
    data: url === '/test-cases' ? [{ ...row }] : url === '/features/7' ? { title: '银行业务' }
      : url === '/features/7/requirements' ? [{ id: 3, title: row.requirement_title }] : [],
  } as any))
  await router.push('/test-cases/TC0012')
  const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
  const w = mount(RouterView, { global: { plugins: [router, pinia, i18n] } })
  await flushPromises()
  return { w, router }
}

describe('standalone test case', () => {
  it('loads a shared key independently of the project filter and blocks read-only writes', async () => {
    const { w } = await openPage()
    expect(api.get).toHaveBeenCalledWith('/test-cases', { _silent: true, _skipProject: true })
    for (const text of ['TC0012', '银行业务', '账户查询', '账户服务', '已登录', '选择账户\n查询余额', '展示余额', 'Java']) {
      expect(w.text()).toContain(text)
    }
    expect(w.get('a[href="/test-cases"]').text()).toContain('返回')
    const actions = w.findAll('button[aria-disabled=true]')
    expect(actions).toHaveLength(4)
    for (const action of actions) await action.trigger('click')
    expect(api.put).not.toHaveBeenCalled()
    expect(api.delete).not.toHaveBeenCalled()
  })

  it('clears stale data on navigation, retries errors and supports numeric links', async () => {
    const { w, router } = await openPage()
    await router.push('/test-cases/TC9999')
    await flushPromises()
    expect(w.get('[role=alert]').text()).toContain('不存在')
    expect(w.text()).not.toContain(row.title)
    vi.mocked(api.get).mockRejectedValueOnce(new Error('offline'))
    await router.push('/test-cases/4')
    await flushPromises()
    expect(w.get('[role=alert]').text()).toContain('offline')
    await w.get('[role=alert] button').trigger('click')
    await flushPromises()
    expect(w.text()).toContain(row.title)
  })

  it('preserves trace fields on marking results and leaves the deleted case', async () => {
    const { w, router } = await openPage(true)
    const action = (text: string) => w.findAll('button').find(b => b.text() === text)!
    await action('标记通过').trigger('click')
    await flushPromises()
    expect(api.put).toHaveBeenCalledWith('/test-cases/4', { ...row, result: 'pass' })
    await action('删除').trigger('click')
    await flushPromises()
    expect(api.delete).toHaveBeenCalledWith('/test-cases/4')
    expect(router.currentRoute.value.path).toBe('/test-cases')
  })

  it('keeps the linked requirement when editing just the title and refreshes the page', async () => {
    HTMLDialogElement.prototype.showModal = function () { this.setAttribute('open', '') }
    HTMLDialogElement.prototype.close = function () { this.removeAttribute('open') }
    const { w } = await openPage(true)
    await w.findAll('button').find(b => b.text() === '编辑')!.trigger('click')
    await flushPromises()
    await w.get('dialog input').setValue('更新余额查询')
    vi.mocked(api.get).mockResolvedValueOnce({ data: [{ ...row, title: '更新余额查询' }] })
    await w.get('dialog .btn-primary').trigger('click')
    await flushPromises()
    expect(api.put).toHaveBeenCalledWith('/test-cases/4', { ...row, title: '更新余额查询' })
    expect(w.get('h1').text()).toBe('更新余额查询')
  })
})
