// @vitest-environment jsdom
// DeniedButton.spec.ts — the permission-denied expression of the disabled-semantics matrix
// (docs/specs/2026-11-15-rbac-denied-expression-matrix.md): unlike a state-disabled button
// (native :disabled), a denied button stays focusable/activatable and explains itself —
// aria-disabled + the daisyUI btn-disabled visual, click swallowed with a warning toast.
// The real feedback module is used (not mocked) so the toast queue is observable.
import { describe, expect, it, beforeEach, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { h } from 'vue'
import { toasts } from '../feedback'
import DeniedButton from '../DeniedButton.vue'

beforeEach(() => {
  toasts.splice(0, toasts.length)
})

describe('DeniedButton', () => {
  it('denied: renders aria-disabled + btn-disabled visual and merges the parent class', () => {
    const w = mount(DeniedButton, {
      props: { denied: true, deniedReason: '需要「管理物料配置」权限，可联系管理员' },
      attrs: { class: 'btn btn-primary btn-sm' },
      slots: { default: () => '接入代码库' },
    })
    const btn = w.find('button')
    expect(btn.attributes('aria-disabled')).toBe('true')
    expect(btn.attributes('class')).toContain('btn-primary') // transparent attrs: parent class survives
    expect(btn.attributes('class')).toContain('btn-disabled') // visual parity with the old gray
    expect(btn.attributes('title')).toBe('需要「管理物料配置」权限，可联系管理员') // hover reason
  })

  it('denied: click does not emit and queues a warning toast with the reason', async () => {
    const w = mount(DeniedButton, {
      props: { denied: true, deniedReason: '需要「管理缺陷」权限，可联系管理员' },
      slots: { default: () => '新建缺陷' },
    })
    await w.find('button').trigger('click')
    expect(w.emitted('click')).toBeUndefined()
    expect(toasts.map((x) => `${x.type}:${x.msg}`)).toContain('warning:需要「管理缺陷」权限，可联系管理员')
  })

  it('denied: the swallowed click does not bubble to surrounding rows', async () => {
    const spy = vi.fn()
    const host = mount({
      render: () =>
        h('div', { onClick: spy }, [
          h(DeniedButton, { denied: true, deniedReason: 'r', onClick: () => spy() }),
        ]),
    })
    await host.find('button').trigger('click')
    expect(spy).not.toHaveBeenCalled()
  })

  it('allowed: plain button — no aria-disabled, click passes through untouched', async () => {
    const w = mount(DeniedButton, {
      props: { denied: false, deniedReason: '需要权限' },
      slots: { default: () => '接入代码库' },
    })
    const btn = w.find('button')
    expect(btn.attributes('aria-disabled')).toBeUndefined()
    expect(btn.attributes('class')).not.toContain('btn-disabled')
    expect(btn.attributes('title')).toBeUndefined()
    await btn.trigger('click')
    expect(w.emitted('click')).toHaveLength(1)
    expect(toasts).toHaveLength(0)
  })
})
