// Defect-domain api (sidebar IA spec §11, backend Task S9): response bodies pass through
// backend snake_case as-is (same convention as pipelines.ts). Reads ride feature:read;
// writes (create/update/transition) require defect:write.
import { api } from './http'

export interface Defect {
  id: number
  key?: string
  title: string
  severity: string // blocker | major | minor
  status: string // open | in_progress | fixed | verified | wont_fix
  source: string // manual | pipeline (test failure) | agent (coding-agent report)
  feature_id: number // required > 0 on create/update (§14.5); legacy rows may still read 0
  repo_id: number // 0 = none
  description: string
  preconditions: string
  steps: string
  expected: string
  pipeline_run_id: number // P1 dedup key part, 0 = none
  test_case_id: number // P1 dedup key part, 0 = none
  assignee_id?: number // lifecycle owner, keyed by user id
  assignee?: string // display-name projection
  reject_reason?: string // mandatory refusal reason (last rejection)
  created_by: string
  created_at: string
  updated_at: string
  // list projections (gorm:"-")
  feature_title?: string
  repo_name?: string
}

export interface DefectEvent {
  id: number
  defect_id: number
  from_status: string
  to_status: string
  actor: string
  at: string
}

export interface DefectFilters {
  status?: string
  severity?: string
  feature_id?: number
  // Scale-readiness D5: server pagination — any of page/size/q flips the /defects
  // envelope shape. Callers must OMIT empty-string q/status/severity and 0 feature_id
  // (the T2 carry ruling: empty-string params never travel).
  q?: string
  page?: number
  size?: number
}

export const listDefects = (filters: DefectFilters = {}) =>
  api.get('/defects', { params: { ...filters }, _silent: true })

// silent=true serves the detail page fetcher (useAsyncPage surfaces failures via ErrorState, no toast)
export const getDefect = (id: number | string, silent = false) =>
  api.get(`/defects/${id}`, silent ? { _silent: true } : undefined)

export const createDefect = (b: Partial<Defect>) => api.post('/defects', b)

// Full-replace of editable fields (severity re-validated server-side; status never changes here)
export const updateDefect = (id: number | string, b: Partial<Defect>) => api.put(`/defects/${id}`, b)

// State-machine move (body {"to"}): illegal edges → 409 DEFECT_STATE_INVALID;
// wont_fix reopen is admin-only server-side (403 PERM_DENIED for non-admins)
export const transitionDefect = (id: number | string, to: string) =>
  api.post(`/defects/${id}/transition`, { to })

export const listDefectEvents = (id: number | string, silent = true) =>
  api.get(`/defects/${id}/events`, silent ? { _silent: true } : undefined)

// ---------- 2026-11-19 lifecycle: assignment / rejection / collaboration comments ----------
export interface DefectComment {
  id: number
  defect_id: number
  author_id: number // edit authorization key (names are not unique) — mirrors DocComment
  author: string
  body: string
  attachments: string // JSON [{name,file}]
  edited: boolean
  created_at: string
  updated_at: string
}
export const assignDefect = (id: number | string, userId: number) =>
  api.put(`/defects/${id}/assign`, { user_id: userId })
export const rejectDefect = (id: number | string, reason: string) =>
  api.post(`/defects/${id}/reject`, { reason })
export const listDefectComments = (id: number | string) =>
  api.get(`/defects/${id}/comments`, { _silent: true })
export const postDefectComment = (id: number | string, form: FormData) =>
  api.post(`/defects/${id}/comments`, form, { _silent: true, headers: { 'Content-Type': 'multipart/form-data' } })
export const editDefectComment = (cid: number | string, body: string) =>
  api.put(`/defect-comments/${cid}`, { body })
