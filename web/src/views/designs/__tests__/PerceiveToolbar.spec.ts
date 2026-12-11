// @vitest-environment jsdom
// PerceiveToolbar.spec.ts — the batch-perception dispatch entry (design-auto-perception
// Task 15, spec §5.1): the daisyUI dropdown rendered in the DataTable #toolbar slot.
// Pinned here: the three trigger states (denied / running / dropdown), the menu shape
// (contextual all-repos item + separator + scrollable per-repo list), the global
// project-switcher label flip (spec v1.2: the LABEL follows context while the per-repo
// list stays the composable's unfiltered repos and dispatch('all') remains the single
// all-action — the backend scopes by project id), and the disabled-semantics matrix
// (real :disabled + spinner while running, :disabled + tooltip with no repos,
// aria-disabled + toast when denied — the DeniedButton matrix, not a bare button).
import { describe, it, expect, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'
import { toasts } from '../../../ui/feedback'
import { currentProjectId } from '../../../stores/project'

import PerceiveToolbar from '../PerceiveToolbar.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const REPOS = [
  { id: 1, name: 'repo-a' },
  { id: 2, name: 'repo-b' },
]

const mountToolbar = (props: Record<string, any> = {}) =>
  mount(PerceiveToolbar, {
    props: { repos: REPOS, phase: 'idle', canWrite: true, deniedText: '需要「管理物料配置」权限', ...props },
    global: { plugins: [i18n] },
  })

beforeEach(() => {
  toasts.splice(0, toasts.length)
  currentProjectId.value = 0
  localStorage.clear()
})

describe('PerceiveToolbar — dropdown state (idle / terminal / dispatch failure)', () => {
  it('renders the outline trigger and the menu: contextual all-repos item + separator + scrollable per-repo list', () => {
    const w = mountToolbar()
    const trigger = w.findAll('button').find((b) => b.text().includes('AI 探查'))!
    expect(trigger).toBeTruthy()
    expect(trigger.attributes('class')).toContain('btn-outline')
    // The per-repo list is its own max-h-40 scroll region (spec §5.1 wireframe), separated
    // from the pinned all-repos action by a separator.
    expect(w.find('.dropdown-content [role="separator"]').exists()).toBe(true)
    expect(w.find('.dropdown-content .max-h-40.overflow-y-auto').exists()).toBe(true)
    const items = w.findAll('.dropdown-content button')
    expect(items.map((b) => b.text())).toEqual(['全部仓库 (2)', 'repo-a', 'repo-b'])
  })

  it("menu item 1 emits dispatch('all'); a per-repo item emits dispatch([id])", async () => {
    const w = mountToolbar()
    const items = w.findAll('.dropdown-content button')
    await items[0].trigger('click')
    await items[2].trigger('click')
    expect(w.emitted('dispatch')).toEqual([['all'], [[2]]])
  })

  it('project selected: the label flips to all repos in project while the per-repo list stays unfiltered (label-only, spec v1.2)', () => {
    currentProjectId.value = 7
    const w = mountToolbar()
    const items = w.findAll('.dropdown-content button')
    expect(items[0].text()).toBe('项目内全部仓库 (2)')
    expect(items.map((b) => b.text()).slice(1)).toEqual(['repo-a', 'repo-b'])
  })

  it('no repos (loaded): real :disabled on the trigger + the noRepo tooltip', () => {
    const w = mountToolbar({ repos: [] })
    const trigger = w.findAll('button')[0]
    expect(trigger.attributes('disabled')).toBeDefined()
    expect(trigger.attributes('title')).toBe('暂无可探查的代码库，请先注册代码库')
  })

  it('repos still loading: disabled without the no-repo tooltip (loading is not "no repos")', () => {
    const w = mountToolbar({ repos: [], loading: true })
    const trigger = w.findAll('button')[0]
    expect(trigger.attributes('disabled')).toBeDefined()
    expect(trigger.attributes('title')).toBeUndefined()
  })
})

describe('PerceiveToolbar — running state', () => {
  it('strip visible: no dropdown at all, one real :disabled spinner button carrying the running copy', () => {
    const w = mountToolbar({ phase: 'running', stripVisible: true })
    expect(w.find('.dropdown').exists()).toBe(false)
    const btns = w.findAll('button')
    expect(btns).toHaveLength(1)
    expect(btns[0].attributes('disabled')).toBeDefined()
    expect(btns[0].text()).toContain('正在探查')
    expect(btns[0].find('.loading-spinner').exists()).toBe(true)
  })

  it('strip dismissed: the spinner button becomes the restore affordance (spec §5.2 v1.2) — no dispatch', async () => {
    const w = mountToolbar({ phase: 'running', stripVisible: false })
    const btn = w.findAll('button')[0]
    expect(btn.attributes('disabled')).toBeUndefined()
    await btn.trigger('click')
    expect(w.emitted('restore')).toHaveLength(1)
    expect(w.emitted('dispatch')).toBeUndefined()
  })
})

describe('PerceiveToolbar — denied state (DeniedButton matrix)', () => {
  it('aria-disabled + explaining toast on click; no menu rendered, no dispatch emitted', async () => {
    const w = mountToolbar({ canWrite: false })
    expect(w.find('.dropdown').exists()).toBe(false)
    const btns = w.findAll('button')
    expect(btns).toHaveLength(1)
    expect(btns[0].attributes('aria-disabled')).toBe('true')
    await btns[0].trigger('click')
    expect(w.emitted('dispatch')).toBeUndefined()
    expect(toasts.map((x) => `${x.type}:${x.msg}`)).toContain('warning:需要「管理物料配置」权限')
  })
})
