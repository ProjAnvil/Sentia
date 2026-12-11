// @vitest-environment jsdom
// permissions.own-content.spec.ts — the own-content rules (author-or-admin) mirrored
// from the backend: doc-comment EDIT and defect-comment EDIT are author-or-admin only
// (internal/server/comments.go:164-181, internal/server/defects.go:370-388), keyed by
// author USER ID — display names carry no uniqueness, so two users sharing a name must
// not edit each other's comments, and legacy author_id=0 rows fall to admin only.
// The frontend affordances under test:
//   - CommentThread (the shared forum thread): already id-keyed (canEdit) — pinned here;
//   - DefectDetail's defect-comment edit: was name-keyed (c.author === user.name), which
//     surfaced the edit entry for same-name collisions the server then 403s — fixed to
//     the id-keyed condition consistent with the backend and covered below.
// Users land through src/testing/rbac.ts asUser (fetchMe-shaped store state), so the
// role grants are the real seed matrix; note the non-author cases deliberately carry
// defect:write (testing/development) to prove the edit gate is AUTHORSHIP, not the
// domain write action.
import { describe, it, expect, vi, beforeEach, beforeAll } from 'vitest'
import { mount, flushPromises, type VueWrapper } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '../../i18n/zh-CN'
import { asUser, type MockUserOptions } from '../../testing/rbac'

vi.mock('../../api/http', () => ({
  api: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))
vi.mock('../../ui/feedback', () => ({ toast: vi.fn(), confirmDialog: vi.fn() }))
// Mutable route state: DefectDetail resolves /projects/:pkey/defects/:dkey on mount
const routeMock = vi.hoisted(() => ({ params: { pkey: 'P0001', dkey: 'D-0007' }, query: {} as Record<string, string> }))
const routerMock = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn() }))
vi.mock('vue-router', () => ({
  useRoute: () => routeMock,
  useRouter: () => routerMock,
  RouterLink: { props: ['to'], template: '<a><slot /></a>' },
  RouterView: { template: '<div />' },
}))

import { api } from '../../api/http'
import { RouterLink } from 'vue-router'
import { useAuth } from '../../stores/auth'
import CommentThread from '../../ui/CommentThread.vue'
import DefectDetail from '../DefectDetail.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>
const apiPut = api.put as unknown as ReturnType<typeof vi.fn>

// jsdom shims (Defects.page.spec precedent)
beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
  Element.prototype.scrollIntoView = function () {}
})

// ---------- Identity fixtures: the authorship matrix the backend enforces ----------
// Author id 2 (name A); another plain member id 21 (name B); a DIFFERENT user id 30 who
// happens to share the same display name (the collision the id-keyed gate must survive);
// an admin. Comment rows below cover: own / other's / same-name-other's / legacy no-id.
const USERS = {
  author: { id: 2, name: '张三', role: 'development' }, // has defect:write, authored rows 5/15
  other: { id: 21, name: '王五', role: 'testing' }, // has defect:write too — NOT the author
  sameName: { id: 30, name: '张三', role: 'product' }, // shares the author's DISPLAY NAME only
  admin: { id: 1, name: 'Root', isAdmin: true },
} satisfies Record<string, MockUserOptions>

const noAtts = JSON.stringify([])
const baseComment = (over: Record<string, any>) => ({
  body: 'body', attachments: noAtts, edited: false,
  created_at: '2026-11-20 10:00', updated_at: '2026-11-20 10:00', ...over,
})

// ---------- Fixtures: spec doc thread + defect detail (nested-key resolution included) ----------
const COMMENTS = [
  baseComment({ id: 5, entity_type: 'spec', entity_id: 11, author_id: 2, author: '张三', body: 'own comment' }),
  baseComment({ id: 6, entity_type: 'spec', entity_id: 11, author_id: 9, author: '李四', body: "another user's comment" }),
  baseComment({ id: 7, entity_type: 'spec', entity_id: 11, author_id: 30, author: '张三', body: 'same display name, different user' }),
  baseComment({ id: 8, entity_type: 'spec', entity_id: 11, author_id: 0, author: '张三', body: 'legacy row without author id' }),
]
const DEFECT = {
  id: 7, key: 'D-0007', title: 'payment callback lost', severity: 'major', status: 'open',
  source: 'manual', feature_id: 3, feature_title: 'F3', repo_id: 0, repo_name: '',
  description: '', preconditions: '', steps: '', expected: '', pipeline_run_id: 0,
  test_case_id: 0, created_by: 'qa', created_at: '2026-11-20 10:00', updated_at: '2026-11-20 10:00',
}
const DEFECT_COMMENTS = [
  baseComment({ id: 15, defect_id: 7, author_id: 2, author: '张三', body: 'own defect comment' }),
  baseComment({ id: 16, defect_id: 7, author_id: 9, author: '李四', body: "another user's defect comment" }),
  baseComment({ id: 17, defect_id: 7, author_id: 30, author: '张三', body: 'same display name, different user' }),
]

function apiGetImpl(url: string) {
  if (url === '/comments/spec/11') return Promise.resolve({ data: COMMENTS })
  if (url === '/projects') return Promise.resolve({ data: [{ id: 1, key: 'P0001', name: 'P1' }] })
  if (url === '/features/3') return Promise.resolve({ data: { id: 3, key: 'F-0003', project_id: 1 } })
  // key-resolution fetch (project-filtered, no pagination params → legacy bare array)
  if (url === '/defects') return Promise.resolve({ data: [DEFECT] })
  if (url === '/defects/7') return Promise.resolve({ data: DEFECT })
  if (url === '/defects/7/events') return Promise.resolve({ data: [] })
  if (url === '/defects/7/comments') return Promise.resolve({ data: DEFECT_COMMENTS })
  return Promise.resolve({ data: [] })
}

function mountAs(user: MockUserOptions, component: any, extra: Record<string, unknown> = {}): VueWrapper<any> {
  apiGet.mockImplementation(apiGetImpl as any)
  apiPut.mockResolvedValue({ data: { ok: true } })
  const pinia = createPinia()
  setActivePinia(pinia)
  asUser(useAuth(), user)
  return mount(component, { ...extra, global: { plugins: [i18n, pinia], components: { RouterLink } } })
}

beforeEach(() => {
  vi.clearAllMocks()
  localStorage.clear()
  routeMock.params = { pkey: 'P0001', dkey: 'D-0007' }
  routeMock.query = {}
})

describe('CommentThread — doc-comment edit is author-or-admin, keyed by author id', () => {
  it("another member (with defect:write even) sees NO edit affordance on anyone's comments", async () => {
    const w = mountAs(USERS.other, CommentThread, { props: { type: 'spec', entityId: 11 } })
    await flushPromises()
    for (const id of [5, 6, 7, 8]) {
      expect(w.find(`[data-testid="comment-edit-${id}"]`).exists(), `comment ${id}`).toBe(false)
    }
    expect(apiPut).not.toHaveBeenCalled()
    w.unmount()
  })

  it('the author sees edit on OWN comment only — not on others’, same-name collisions, or legacy no-id rows; save PUTs', async () => {
    const w = mountAs(USERS.author, CommentThread, { props: { type: 'spec', entityId: 11 } })
    await flushPromises()
    expect(w.find('[data-testid="comment-edit-5"]').exists()).toBe(true) // own row
    // 6 = another user; 7 = same DISPLAY NAME but different user id; 8 = legacy author_id=0
    expect(w.find('[data-testid="comment-edit-6"]').exists()).toBe(false)
    expect(w.find('[data-testid="comment-edit-7"]').exists()).toBe(false)
    expect(w.find('[data-testid="comment-edit-8"]').exists()).toBe(false)

    // the visible affordance is real: inline edit + save fires the PUT through the client
    await w.find('[data-testid="comment-edit-5"]').trigger('click')
    await w.find('[data-testid="comment-item-5"] textarea').setValue('updated own comment')
    await w.find('[data-testid="comment-edit-save-5"]').trigger('click')
    await flushPromises()
    expect(apiPut).toHaveBeenCalledWith('/comments/5', { body: 'updated own comment' })
    w.unmount()
  })

  it('an admin sees edit on OTHERS’ comments (and legacy rows) and the save path PUTs', async () => {
    const w = mountAs(USERS.admin, CommentThread, { props: { type: 'spec', entityId: 11 } })
    await flushPromises()
    // admin reaches every row incl. another user's (6) and the legacy no-id row (8)
    for (const id of [5, 6, 7, 8]) {
      expect(w.find(`[data-testid="comment-edit-${id}"]`).exists(), `comment ${id}`).toBe(true)
    }
    await w.find('[data-testid="comment-edit-6"]').trigger('click')
    await w.find('[data-testid="comment-item-6"] textarea').setValue('admin edit of another user’s comment')
    await w.find('[data-testid="comment-edit-save-6"]').trigger('click')
    await flushPromises()
    expect(apiPut).toHaveBeenCalledWith('/comments/6', { body: 'admin edit of another user’s comment' })
    w.unmount()
  })
})

describe('DefectDetail — defect-comment edit is author-or-admin, keyed by author id', () => {
  const editBtn = (w: VueWrapper<any>, cid: number) =>
    w.find(`[data-testid="defect-comment-${cid}"]`).findAll('button').find((b) => b.text() === '编辑')

  it("another member with defect:write sees NO edit affordance (authorship gates the comment, not the domain action)", async () => {
    const w = mountAs(USERS.other, DefectDetail)
    await flushPromises()
    for (const cid of [15, 16, 17]) {
      expect(editBtn(w, cid), `defect comment ${cid}`).toBeUndefined()
    }
    expect(apiPut).not.toHaveBeenCalled()
    w.unmount()
  })

  it('the author sees edit on OWN comment only — the same-name row 17 stays hidden; save PUTs /defect-comments/:id', async () => {
    const w = mountAs(USERS.author, DefectDetail)
    await flushPromises()
    expect(editBtn(w, 15)).toBeDefined() // own row
    expect(editBtn(w, 16)).toBeUndefined() // another user's row
    // same DISPLAY NAME, different author_id — the name-keyed gate used to leak here (403 on save)
    expect(editBtn(w, 17)).toBeUndefined()

    await editBtn(w, 15)!.trigger('click')
    await w.find('[data-testid="defect-comment-15"] textarea').setValue('updated defect comment')
    await w.find('[data-testid="defect-comment-15"]').findAll('button').find((b) => b.text() === '保存')!.trigger('click')
    await flushPromises()
    expect(apiPut).toHaveBeenCalledWith('/defect-comments/15', { body: 'updated defect comment' })
    w.unmount()
  })

  it('an admin sees edit on OTHERS’ defect comments and the save path PUTs', async () => {
    const w = mountAs(USERS.admin, DefectDetail)
    await flushPromises()
    for (const cid of [15, 16, 17]) {
      expect(editBtn(w, cid), `defect comment ${cid}`).toBeDefined()
    }
    await editBtn(w, 16)!.trigger('click')
    await w.find('[data-testid="defect-comment-16"] textarea').setValue('admin edit of another user’s defect comment')
    await w.find('[data-testid="defect-comment-16"]').findAll('button').find((b) => b.text() === '保存')!.trigger('click')
    await flushPromises()
    expect(apiPut).toHaveBeenCalledWith('/defect-comments/16', { body: 'admin edit of another user’s defect comment' })
    w.unmount()
  })
})
