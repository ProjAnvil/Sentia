// @vitest-environment jsdom
// useDesignsCrud.spec.ts — the shared draft-CRUD state machine for DatabaseDesigns /
// EnumDesigns (batch3 task D). Composable-contract slice: dialog/editing state, the
// confirm/reject/delete request matrix (danger-confirm cancel paths must fire ZERO
// requests), rbac guard on draft disposal, and submit()'s verbatim passthrough of
// buildPutBody to api.put. The pages' real PUT echo bodies (the e2e-blind "edit echo
// 400" risk) are pinned by the page-mounted describe blocks below.
import { describe, it, expect, vi, beforeEach, beforeAll } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'

vi.mock('../../../api/http', () => ({
  api: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))
vi.mock('../../../ui/feedback', () => ({ toast: vi.fn(), confirmDialog: vi.fn() }))

import { api, errMsg } from '../../../api/http'
import { toast, confirmDialog } from '../../../ui/feedback'
import { useDesignsCrud, type DesignsCrudConfig } from '../useDesignsCrud'
import DatabaseDesigns from '../../DatabaseDesigns.vue'
import EnumDesigns from '../../EnumDesigns.vue'
import { useAuth } from '../../../stores/auth'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

interface Row { id: number; name: string; status: string; source: string }

const ROW: Row = { id: 7, name: 'core_banking', status: 'draft', source: 'ai' }

// The composable lives in a component setup context (useI18n/useAuth/onMounted); a bare
// harness component hosts it. load is the page's fetcher — observing its call count is
// how reload() (every mutation ends with one) is asserted.
function makeCrud(overrides: Partial<DesignsCrudConfig<Row>> = {}, admin = true) {
  const cfg: DesignsCrudConfig<Row> = {
    apiBase: '/design/db',
    displayName: (r) => r.name,
    i18nKeys: {
      rejectText: 'designs.rejectText', rejectTitle: 'designs.rejectTitle',
      deleteText: 'designs.deleteTextDatabase', deleteTitle: 'designs.deleteTitle',
    },
    load: vi.fn(async () => ({ list: [ROW] })),
    buildPutBody: vi.fn((editing: Row, form: Record<string, any>) => ({ id: editing.id, repo_id: editing.id, name: form.name })),
    reset: vi.fn(),
    createForm: () => ({ repo_id: 1 }),
    editForm: (r) => ({ name: r.name }),
    ...overrides,
  }
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuth().user = admin ? { is_admin: true } : { is_admin: false }
  let crud!: ReturnType<typeof useDesignsCrud<Row>>
  mount(
    { setup() { crud = useDesignsCrud<Row>(cfg); return () => null } },
    { global: { plugins: [i18n, pinia] } },
  )
  return { crud, cfg }
}

const apiPost = api.post as unknown as ReturnType<typeof vi.fn>
const apiPut = api.put as unknown as ReturnType<typeof vi.fn>
const apiDelete = api.delete as unknown as ReturnType<typeof vi.fn>
const confirmMock = confirmDialog as unknown as ReturnType<typeof vi.fn>
const toastMock = toast as unknown as ReturnType<typeof vi.fn>

beforeEach(() => {
  vi.clearAllMocks()
  apiPost.mockResolvedValue({ data: {} })
  apiPut.mockResolvedValue({ data: {} })
  apiDelete.mockResolvedValue({ data: {} })
  confirmMock.mockResolvedValue(false)
})

describe('useDesignsCrud — dialog state machine', () => {
  it('openCreate clears editing, resets the form with createForm() and opens the dialog', () => {
    const { crud, cfg } = makeCrud()
    crud.openEdit(ROW)
    crud.openCreate()
    expect(crud.editing.value).toBeNull()
    expect(cfg.reset).toHaveBeenLastCalledWith({ repo_id: 1 })
    expect(crud.dlg.value).toBe(true)
  })

  it('openEdit stores the row, resets the form with editForm(row) and opens the dialog', () => {
    const { crud, cfg } = makeCrud()
    crud.openEdit(ROW)
    // editing.value is the reactive proxy of the row — assert identity by content
    expect(crud.editing.value).toMatchObject(ROW)
    expect(crud.editing.value?.id).toBe(7)
    expect(cfg.reset).toHaveBeenCalledWith({ name: 'core_banking' })
    expect(crud.dlg.value).toBe(true)
  })

  it('exposes the useAsyncPage passthrough and its list', async () => {
    const { crud, cfg } = makeCrud()
    expect(cfg.load).toHaveBeenCalledTimes(1) // onMounted(reload)
    await flushPromises() // the fetcher promise settles and fills data
    expect(crud.list.value).toEqual([ROW])
    expect(crud.loading.value).toBe(false)
    expect(crud.error.value).toBeNull()
  })

  it('canWrite/deniedText come from the entity:write rbac surface', () => {
    const { crud } = makeCrud({}, false)
    expect(crud.canWrite.value).toBe(false)
    expect(crud.deniedText).toContain('管理物料配置')
  })
})

describe('useDesignsCrud — submit()', () => {
  it('edit: api.put receives buildPutBody(editing, form) VERBATIM at {apiBase}/{id}, then closes and reloads', async () => {
    const { crud, cfg } = makeCrud()
    crud.openEdit(ROW)
    const run = vi.fn(async (fn: () => Promise<void>) => { await fn() })
    await crud.submit(run, { name: 'renamed', description: 'd' })
    expect(apiPut).toHaveBeenCalledTimes(1)
    expect(apiPut).toHaveBeenCalledWith('/design/db/7', { id: 7, repo_id: 7, name: 'renamed' })
    expect(cfg.buildPutBody).toHaveBeenCalledWith(ROW, { name: 'renamed', description: 'd' })
    expect(crud.dlg.value).toBe(false)
    expect(cfg.load).toHaveBeenCalledTimes(2) // mount + reload after save
    expect(crud.saving.value).toBe(false)
  })

  it('create: api.post receives the form as-is at {apiBase}', async () => {
    const { crud } = makeCrud()
    crud.openCreate()
    const run = vi.fn(async (fn: () => Promise<void>) => { await fn() })
    await crud.submit(run, { repo_id: 1, name: 'new' })
    expect(apiPut).not.toHaveBeenCalled()
    expect(apiPost).toHaveBeenCalledWith('/design/db', { repo_id: 1, name: 'new' })
    expect(crud.dlg.value).toBe(false)
  })

  it('failure: toasts errMsg and keeps the dialog open for correction', async () => {
    const { crud } = makeCrud()
    crud.openCreate()
    apiPost.mockRejectedValueOnce({ response: { data: { error: 'boom' } } })
    const run = vi.fn(async (fn: () => Promise<void>) => { await fn() })
    await crud.submit(run, { repo_id: 1 })
    expect(errMsg).toHaveBeenCalled()
    expect(toastMock).toHaveBeenCalledWith('boom', 'error')
    expect(crud.dlg.value).toBe(true)
    expect(crud.saving.value).toBe(false)
  })
})

describe('useDesignsCrud — row actions request matrix', () => {
  it('confirmRow: POST {apiBase}/{id}/confirm then reload', async () => {
    const { crud, cfg } = makeCrud()
    await crud.confirmRow(ROW)
    expect(apiPost).toHaveBeenCalledWith('/design/db/7/confirm')
    expect(cfg.load).toHaveBeenCalledTimes(2)
  })

  it('confirmRow: a reader (no entity:write) fires no request at all', async () => {
    const { crud } = makeCrud({}, false)
    await crud.confirmRow(ROW)
    expect(apiPost).not.toHaveBeenCalled()
  })

  it('rejectRow cancel: confirmDialog resolves false → ZERO requests, no reload', async () => {
    const { crud, cfg } = makeCrud()
    confirmMock.mockResolvedValue(false)
    await crud.rejectRow(ROW)
    expect(confirmMock).toHaveBeenCalledTimes(1)
    expect(apiPost).not.toHaveBeenCalled()
    expect(cfg.load).toHaveBeenCalledTimes(1)
  })

  it('rejectRow confirm: danger dialog copy (displayName interpolated) then POST {apiBase}/{id}/reject', async () => {
    const { crud } = makeCrud()
    confirmMock.mockResolvedValue(true)
    await crud.rejectRow(ROW)
    const [text, title, opts] = confirmMock.mock.calls[0]
    expect(text).toBe('拒绝后将删除该设计：core_banking')
    expect(title).toBe('拒绝设计')
    expect(opts).toEqual({ tone: 'danger', confirmText: '拒绝', cancelText: '取消' })
    expect(apiPost).toHaveBeenCalledWith('/design/db/7/reject')
  })

  it('del cancel: confirmDialog resolves false → ZERO delete requests', async () => {
    const { crud, cfg } = makeCrud()
    confirmMock.mockResolvedValue(false)
    await crud.del(ROW)
    expect(apiDelete).not.toHaveBeenCalled()
    expect(cfg.load).toHaveBeenCalledTimes(1)
  })

  it('del confirm: DELETE {apiBase}/{id} then reload', async () => {
    const { crud, cfg } = makeCrud()
    confirmMock.mockResolvedValue(true)
    await crud.del(ROW)
    const [text, , opts] = confirmMock.mock.calls[0]
    expect(text).toBe('删除数据库设计 core_banking？')
    expect(opts).toEqual({ tone: 'danger', confirmText: '删除', cancelText: '取消' })
    expect(apiDelete).toHaveBeenCalledWith('/design/db/7')
    expect(cfg.load).toHaveBeenCalledTimes(2)
  })
})

describe('useDesignsCrud — apiBase parameterization', () => {
  it('the enum config addresses /design/enum with its own delete copy', async () => {
    const { crud } = makeCrud({
      apiBase: '/design/enum',
      displayName: (r) => (r as any).code ?? r.name,
      i18nKeys: {
        rejectText: 'designs.rejectText', rejectTitle: 'designs.rejectTitle',
        deleteText: 'designs.deleteTextEnum', deleteTitle: 'designs.deleteTitle',
      },
    })
    confirmMock.mockResolvedValue(true)
    await crud.del({ ...ROW, code: 'AccountStatus' } as any)
    expect(apiDelete).toHaveBeenCalledWith('/design/enum/7')
    expect(confirmMock.mock.calls[0][0]).toBe('删除枚举设计 AccountStatus？')
    await flushPromises()
  })
})

describe('useDesignsCrud — onMutated hook (unified design registry)', () => {
  it('fires after submit/confirm/reject/delete so DS keys and statuses refresh', async () => {
    const onMutated = vi.fn()
    const { crud } = makeCrud({ onMutated })
    const run = vi.fn(async (fn: () => Promise<void>) => { await fn() })
    await crud.submit(run, { name: 'x' })
    expect(onMutated).toHaveBeenCalledTimes(1)
    await crud.confirmRow(ROW)
    expect(onMutated).toHaveBeenCalledTimes(2)
    confirmMock.mockResolvedValue(true)
    await crud.rejectRow(ROW)
    expect(onMutated).toHaveBeenCalledTimes(3)
    await crud.del(ROW)
    expect(onMutated).toHaveBeenCalledTimes(4)
  })

  it('does not fire on a cancelled dialog or a failed mutation', async () => {
    const onMutated = vi.fn()
    const { crud } = makeCrud({ onMutated })
    confirmMock.mockResolvedValue(false)
    await crud.rejectRow(ROW)
    await crud.del(ROW)
    apiPost.mockRejectedValueOnce({ response: { data: { error: 'boom' } } })
    await crud.confirmRow(ROW)
    expect(onMutated).not.toHaveBeenCalled()
  })
})

// ---------- page-mounted slice: the e2e-blind PUT echo bodies ----------
// designs.spec e2e never edits a design (no PUT at all), yet a wrong echo body is the
// biggest risk of this refactor: the server answers 400 "repo change not allowed" the
// moment an immutable field is missing. These tests mount the REAL pages, drive the
// real edit modal through the DOM and pin each page's exact PUT payload — including
// the DB/Enum asymmetries (DB echoes row.name; Enum takes form.name and additionally
// echoes project_id/code) and the no-cross-contamination key sets.

// jsdom has no native dialog methods: shim the minimum AppModal relies on (ArchiveRecordModal.spec precedent)
beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})

const apiGet = api.get as unknown as ReturnType<typeof vi.fn>

function mountPage(page: typeof DatabaseDesigns | typeof EnumDesigns, lists: Record<string, any[]>) {
  apiGet.mockImplementation((url: string) => Promise.resolve({ data: lists[url] ?? [] }))
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuth().user = { is_admin: true }
  return mount(page, { global: { plugins: [i18n, pinia] } })
}

async function editRowAndSave(w: ReturnType<typeof mountPage>, rowText: string, mutate?: (w: ReturnType<typeof mountPage>) => Promise<void>) {
  await flushPromises() // the page fetch (useAsyncPage onMounted) settles and rows render
  const row = w.findAll('tbody tr').find((tr) => tr.text().includes(rowText))!
  expect(row).toBeTruthy()
  const edit = row.findAll('button').find((b) => b.text() === '编辑')!
  await edit.trigger('click')
  await flushPromises()
  const dlg = w.find('dialog[open]')
  expect(dlg.exists()).toBe(true)
  if (mutate) await mutate(w)
  const save = w.findAll('button').find((b) => b.text() === '保存')!
  await save.trigger('click')
  await flushPromises()
}

const DB_ROW = {
  id: 21, repo_id: 3, database_id: 5, name: 'core_banking', description: 'core tables',
  tables_json: '{"users": {"columns": ["id"]}}', status: 'confirmed', source: 'manual',
}

const ENUM_ROW = {
  id: 31, repo_id: 3, project_id: 9, code: 'AccountStatus', name: '账户状态',
  description: 'acct status', values_json: '{"ACTIVE": 1}', status: 'confirmed', source: 'manual',
}

describe('DatabaseDesigns — PUT echo body (edit path, e2e blind spot)', () => {
  it('echoes repo_id/name/status/source from the row; database_id/description/tables_json from the form; NO project_id/code keys', async () => {
    const w = mountPage(DatabaseDesigns, {
      '/design/db': [DB_ROW],
      '/repos': [{ id: 3, name: 'r3' }],
      '/databases': [{ id: 5, name: 'db5' }],
    })
    // Edit flow: change the description (mutable) and save — everything immutable must echo the row
    await editRowAndSave(w, 'core_banking', async (w2) => {
      await w2.findAll('textarea')[0].setValue('updated desc')
    })
    expect(apiPut).toHaveBeenCalledTimes(1)
    const [url, body] = apiPut.mock.calls[0]
    expect(url).toBe('/design/db/21')
    expect(Object.keys(body).sort()).toEqual(
      ['database_id', 'description', 'id', 'name', 'repo_id', 'source', 'status', 'tables_json'].sort(),
    )
    expect(body).toEqual({
      id: 21,
      repo_id: 3, // echoed: PUT rejects repo changes
      database_id: 5,
      name: 'core_banking', // echoed: (repo, name) is the natural key, immutable after create
      description: 'updated desc', // from the form
      tables_json: '{"users": {"columns": ["id"]}}',
      status: 'confirmed', // echoed
      source: 'manual', // echoed
    })
    expect(body).not.toHaveProperty('project_id')
    expect(body).not.toHaveProperty('code')
  })
})

describe('EnumDesigns — PUT echo body (edit path, e2e blind spot)', () => {
  it('echoes repo_id/project_id/code/status/source from the row; name/description/values_json from the form; NO database_id/tables_json keys', async () => {
    const w = mountPage(EnumDesigns, {
      '/design/enum': [ENUM_ROW],
      '/repos': [{ id: 3, name: 'r3' }],
    })
    // Edit flow: enum name stays EDITABLE (unlike the DB page) — change it and save.
    // Scoped to the open dialog: the table search input also matches input.input.
    await editRowAndSave(w, 'AccountStatus', async (w2) => {
      await w2.find('dialog[open]').findAll('input.input')[0].setValue('账户状态2')
    })
    expect(apiPut).toHaveBeenCalledTimes(1)
    const [url, body] = apiPut.mock.calls[0]
    expect(url).toBe('/design/enum/31')
    expect(Object.keys(body).sort()).toEqual(
      ['code', 'description', 'id', 'name', 'project_id', 'repo_id', 'source', 'status', 'values_json'].sort(),
    )
    expect(body).toEqual({
      id: 31,
      repo_id: 3, // echoed: PUT rejects repo changes
      project_id: 9, // echoed: enum-only field — forgetting it is the classic 400
      code: 'AccountStatus', // echoed: (repo, code) is the natural key, immutable after create
      name: '账户状态2', // from the form: enum name is editable
      description: 'acct status',
      values_json: '{"ACTIVE": 1}',
      status: 'confirmed', // echoed
      source: 'manual', // echoed
    })
    expect(body).not.toHaveProperty('database_id')
    expect(body).not.toHaveProperty('tables_json')
  })
})
