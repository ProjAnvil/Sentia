// @vitest-environment jsdom
// DraftActionsCell.spec.ts — byte-parity pin for the shared row-action cell extracted
// from DatabaseDesigns/EnumDesigns (batch3 task D step 1). Draft rows show the plain
// confirm/reject pair to writers only (readers get no draft disposal actions at all);
// confirmed rows show edit/delete as DeniedButtons — the ee328e8 migration semantics
// carry over (denied click = aria-disabled + warning toast + swallowed), NOT a revert
// to bare buttons. Class strings and button order must stay byte-identical.
import { describe, it, expect, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'
import { toasts } from '../../../ui/feedback'

import DraftActionsCell from '../DraftActionsCell.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

const mountCell = (props: { status: string; canWrite?: boolean; deniedText?: string }) =>
  mount(DraftActionsCell, {
    props: { canWrite: true, deniedText: '需要权限', ...props },
    global: { plugins: [i18n] },
  })

beforeEach(() => {
  toasts.splice(0, toasts.length)
})

describe('DraftActionsCell — draft branch', () => {
  it('writer: confirm/reject in order with the exact former classes, emitting the mapped events', async () => {
    const w = mountCell({ status: 'draft' })
    const btns = w.findAll('button')
    expect(btns.map((b) => b.attributes('class'))).toEqual([
      'btn btn-xs btn-outline btn-primary',
      'btn btn-xs btn-ghost text-error',
    ])
    expect(btns.map((b) => b.text())).toEqual(['确认', '拒绝'])
    await btns[0].trigger('click')
    await btns[1].trigger('click')
    expect(w.emitted('confirm')).toHaveLength(1)
    expect(w.emitted('reject')).toHaveLength(1)
    expect(w.emitted('edit')).toBeUndefined()
    expect(w.emitted('delete')).toBeUndefined()
  })

  it('reader: no draft disposal actions rendered at all (v-if-hidden, not disabled)', () => {
    const w = mountCell({ status: 'draft', canWrite: false })
    expect(w.findAll('button')).toHaveLength(0)
  })
})

describe('DraftActionsCell — confirmed branch (DeniedButton semantics survive)', () => {
  it('writer: edit/delete in order, emitting the mapped events', async () => {
    const w = mountCell({ status: 'confirmed' })
    const btns = w.findAll('button')
    expect(btns).toHaveLength(2)
    expect(btns[0].text()).toBe('编辑')
    expect(btns[1].text()).toBe('删除')
    await btns[0].trigger('click')
    await btns[1].trigger('click')
    expect(w.emitted('edit')).toHaveLength(1)
    expect(w.emitted('delete')).toHaveLength(1)
    expect(w.emitted('confirm')).toBeUndefined()
    expect(w.emitted('reject')).toBeUndefined()
  })

  it('denied: aria-disabled + explaining toast, no event emitted (ee328e8 behavior)', async () => {
    const w = mountCell({ status: 'confirmed', canWrite: false, deniedText: '需要「管理物料配置」权限，可联系管理员' })
    const btns = w.findAll('button')
    expect(btns.map((b) => b.attributes('aria-disabled'))).toEqual(['true', 'true'])
    // Same class set/order the pre-extraction pages produced: DeniedButton's own
    // classes (btn-denied + btn-disabled) precede the fallthrough btn btn-xs …
    expect(btns.map((b) => b.attributes('class'))).toEqual([
      'btn-denied btn-disabled btn btn-xs btn-ghost',
      'btn-denied btn-disabled btn btn-xs btn-ghost text-error',
    ])
    await btns[0].trigger('click')
    expect(w.emitted('edit')).toBeUndefined()
    expect(toasts.map((x) => `${x.type}:${x.msg}`)).toContain('warning:需要「管理物料配置」权限，可联系管理员')
  })
})

describe('DraftActionsCell — bulk review mode (DatabaseDesigns)', () => {
  const mountBulk = (status: string) =>
    mount(DraftActionsCell, {
      props: { status, canWrite: true, deniedText: '需要权限', bulk: true },
      global: { plugins: [i18n] },
    })

  it('hides the per-row confirm/reject on draft rows', () => {
    expect(mountBulk('draft').findAll('button')).toHaveLength(0)
    expect(mountBulk('in_review').findAll('button')).toHaveLength(0)
  })

  it('keeps edit/delete on confirmed rows', () => {
    expect(mountBulk('confirmed').findAll('button').map((b) => b.text())).toEqual(['编辑', '删除'])
  })
})
