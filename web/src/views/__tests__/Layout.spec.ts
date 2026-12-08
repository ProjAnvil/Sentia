// @vitest-environment jsdom
// Layout.spec.ts: app-shell scroll ownership (2026-11-20 sidebar misalignment fix)
// — main is the only scroll owner, a route change closes the <lg drawer and
// resets main to the top, and the rail toggle swaps the aside width forms.
import { describe, expect, it, vi, beforeEach, type Mock } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import { nextTick, ref } from 'vue'
import zh from '../../i18n/zh-CN'

vi.mock('../../api/http', () => ({
  api: { get: vi.fn().mockResolvedValue([]), post: vi.fn() },
  errMsg: vi.fn(() => 'api error text'),
}))

const routeRef = ref<Record<string, unknown>>({ fullPath: '/', path: '/', query: {}, params: {} })
const push = vi.fn()
vi.mock('vue-router', () => ({
  useRoute: () => routeRef.value,
  useRouter: () => ({ push }),
  RouterLink: { props: ['to'], template: '<a><slot /></a>' },
  RouterView: { template: '<div data-testid="routed" />' },
}))
vi.mock('../../router', () => ({ default: { currentRoute: { value: { path: '/' } }, replace: vi.fn() } }))

const authState = {
  user: { id: 1, name: 'Admin', is_admin: true, active_group: 'product' },
  groups: ['product'],
  menus: [],
  mainMenus: [],
  settingMenus: [{ key: 'general' }],
  llmAvailable: true,
  can: () => true,
  switchGroup: vi.fn(),
  logout: vi.fn(),
  fetchMe: vi.fn(),
}
const projectState = {
  projectId: 0,
  projectKey: '',
  projects: [] as { id: number; name: string }[],
  ensureLoaded: vi.fn(),
  setProject: vi.fn(),
  setProjectByKey: vi.fn(),
}
vi.mock('../../stores/auth', () => ({ useAuth: () => authState }))
vi.mock('../../stores/project', () => ({ useProject: () => projectState }))

import Layout from '../Layout.vue'
import { RouterLink, RouterView } from 'vue-router'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

function mountLayout() {
  const pinia = createPinia()
  setActivePinia(pinia)
  return mount(Layout, { global: { plugins: [i18n, pinia], components: { RouterLink, RouterView } } })
}

beforeEach(() => {
  vi.clearAllMocks()
  Object.assign(routeRef.value, { fullPath: '/', path: '/', query: {}, params: {} })
  localStorage.clear()
  // jsdom has no matchMedia; the rail logic polls (min-width: 64rem)
  window.matchMedia = vi.fn().mockReturnValue({
    matches: true,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  }) as unknown as typeof window.matchMedia
  // jsdom ships no Element.scrollTo — the app-shell reset path needs it
  Element.prototype.scrollTo = vi.fn()
})

describe('Layout app shell', () => {
  it('renders the static fallback nav and the scroll-owner main pane', () => {
    const w = mountLayout()
    // 17 fallback rows carry MENU_PATHS mappings (chat/workflows/kanban/…/knowledge-base)
    const links = w.findAll('aside nav.menu a')
    expect(links.length).toBeGreaterThanOrEqual(10)
    // The app shell fix: the main pane is the scroll owner inside the h-dvh column
    const main = w.find('#main')
    expect(main.exists()).toBe(true)
    expect(main.classes()).toContain('overflow-y-auto')
  })

  it('places Execution Overview directly below Kanban, outside the operations module', () => {
    const text = mountLayout().text()
    const kanban = text.indexOf('看板')
    const overview = text.indexOf('执行总览')
    const releases = text.indexOf('发布记录')
    expect(kanban, 'Kanban is present in the fallback nav').toBeGreaterThan(-1)
    expect(overview, 'Execution Overview is present in the fallback nav').toBeGreaterThan(-1)
    expect(overview).toBeGreaterThan(kanban)
    expect(overview).toBeLessThan(releases)
  })

  it('route change closes the drawer and resets the main pane scroll', async () => {
    const w = mountLayout()
    // Open the <lg overlay drawer via its checkbox v-model
    const toggle = w.find('input#nav-drawer')
    await toggle.setValue(true)
    const main = w.find('#main').element as HTMLElement
    ;(main.scrollTo as Mock) = vi.fn()
    // Navigate in-app: the fullPath watcher must close the drawer and zero main.
    // useRoute captured the object at setup — mutate it in place (a real router
    // swaps route fields on the same reactive object, not the reference).
    Object.assign(routeRef.value, { fullPath: '/defects', path: '/defects' })
    await nextTick()
    await nextTick()
    expect((w.find('input#nav-drawer').element as HTMLInputElement).checked).toBe(false)
    expect(main.scrollTo).toHaveBeenCalledWith({ top: 0 })
  })

  it('rail toggle swaps the aside between the wide and icon forms', async () => {
    const w = mountLayout()
    const aside = () => w.find('aside')
    expect(aside().classes()).toContain('w-56')
    await w.find('button[title="收起侧栏"]').trigger('click')
    expect(aside().classes()).toContain('w-16')
    // The rail footer keeps the logout affordance (icon-only form)
    const railLogout = aside().find('button[aria-label="退出"]')
    expect(railLogout.exists()).toBe(true)
    await w.find('button[title="展开侧栏"]').trigger('click')
    expect(aside().classes()).toContain('w-56')
  })

  it('design detail routes activate their owning list menu item', async () => {
    const w = mountLayout()
    Object.assign(routeRef.value, {
      fullPath: '/design/api/DS0001', path: '/design/api/DS0001', query: {}, params: {},
    })
    await nextTick()
    let active = w.findAll('aside nav.menu a.menu-active')
    expect(active).toHaveLength(1)
    expect(active[0].text()).toContain('API 接口')

    Object.assign(routeRef.value, {
      fullPath: '/design/cache/DS0002', path: '/design/cache/DS0002', query: {}, params: {},
    })
    await nextTick()
    active = w.findAll('aside nav.menu a.menu-active')
    expect(active).toHaveLength(1)
    expect(active[0].text()).toContain('缓存设计')
  })
})
