// Feature-domain api (batch3 task E step 1): response bodies pass through backend
// snake_case as-is, no mapping (same convention as pipelines.ts). The module owns
// routing only — error semantics stay with callers: page-load reads bake _silent
// (failures surface via useAsyncPage's ErrorState instead of toasts), and non-fatal
// `.catch(() => ({ data: null }))` degradations live at the call site, not here.
import { api } from './http'

// ---------- feature entity ----------
export const getFeature = (id: number | string) => api.get(`/features/${id}`, { _silent: true })
export const updateFeature = (id: number | string, body: any) => api.put(`/features/${id}`, body)
// Status advancement: to is the target state name; caller owns the danger confirmation
export const advanceFeature = (id: number | string, to: string) => api.post(`/features/${id}/advance`, { to })
// PRD upload (multiformat spec §7): multipart file/url; the 2xx data carries the prd_documents
// row shape below (duplicated=true = same-feature sha256 already stored, nothing re-indexed).
export const uploadPrd = (id: number | string, form: FormData) => api.post(`/features/${id}/prd`, form)

// ---------- PRD documents (PRD multiformat spec §7) ----------
// Wire shape of every list/detail row (snake_case passthrough). status: parsing → ready/failed;
// transcription progress rides images_done/images (ready is not "all images done" — the list
// polls those two counters while any doc lags).
export interface PrdDoc {
  id: number
  original_name: string
  mime_type: string
  size: number
  sha256: string
  chars: number
  tables: number
  images: number
  images_done: number
  status: 'parsing' | 'ready' | 'failed'
  degraded: string
  source: 'upload' | 'url'
  duplicated?: boolean
}
// List == the transcription polling endpoint (silent: the card owns its degraded display).
export const listPrdDocs = (id: number | string) => api.get(`/features/${id}/prd`, { _silent: true })
// Detail incl. parsed_markdown (transcription review).
export const getPrdDoc = (id: number | string, docId: number | string) =>
  api.get(`/features/${id}/prd/${docId}`, { _silent: true })
// Original binary — the ONE non-envelope endpoint: the middleware wraps JSON only, so the blob
// response flows through unwrapEnvelope's defensive passthrough untouched (http.spec covers it).
// ?download=1 switches Content-Disposition to attachment with the display name.
export const getPrdFile = (id: number | string, docId: number | string, download = false) =>
  api.get(`/features/${id}/prd/${docId}/file`, {
    responseType: 'blob',
    params: download ? { download: 1 } : undefined,
  })
export const deletePrdDoc = (id: number | string, docId: number | string) =>
  api.delete(`/features/${id}/prd/${docId}`)

// ---------- PRD-level microservice declarations (§9.2 feature_repos) ----------
export const listFeatureRepos = (id: number | string) => api.get(`/features/${id}/repos`, { _silent: true })
export const replaceFeatureRepos = (id: number | string, repoIds: number[]) =>
  api.put(`/features/${id}/repos`, { repoIds })

// ---------- workflow runs / nodes ----------
export const listFeatureRuns = (id: number | string) => api.get(`/features/${id}/runs`, { _silent: true })
export const createFeatureRun = (id: number | string) => api.post(`/features/${id}/runs`, {})
export const getRunNodes = (runId: number | string) => api.get(`/runs/${runId}/nodes`, { _silent: true })
export const pauseRun = (runId: number | string) => api.post(`/runs/${runId}/pause`)
export const resumeRun = (runId: number | string) => api.post(`/runs/${runId}/resume`)
// Gate "approve" carries no confirmation by convention (§5.2): the button itself is the explicit action
export const approveNode = (runId: number | string, node: string, comment: string) =>
  api.post(`/runs/${runId}/nodes/${node}/approve`, { comment })
// §9.4 c: reject_target may use the B4:SR{id} extended shard encoding
export const rejectNode = (runId: number | string, node: string, body: { comment: string; reject_target?: string }) =>
  api.post(`/runs/${runId}/nodes/${node}/reject`, body)
export const rerunNode = (runId: number | string, node: string) => api.post(`/runs/${runId}/nodes/${node}/rerun`)
export const branchNode = (runId: number | string, node: string) => api.post(`/runs/${runId}/nodes/${node}/branch`)

// ---------- requirement entries (B2) ----------
export const listRequirements = (featureId: number | string) =>
  api.get(`/features/${featureId}/requirements`, { _silent: true })
export const updateRequirement = (id: number | string, body: any) => api.put(`/requirements/${id}`, body)
export const deleteRequirement = (id: number | string) => api.delete(`/requirements/${id}`)
export const replaceRequirementRepos = (requirementId: number | string, repos: any[]) =>
  api.put(`/requirements/${requirementId}/repos`, repos)

// ---------- artifacts (§9.8 flat specs + B4/B5/B7 outputs) ----------
export const getArtifacts = (featureId: number | string) => api.get(`/features/${featureId}/artifacts`, { _silent: true })
export const listSpecVersions = (featureId: number | string) => api.get(`/features/${featureId}/specs`, { _silent: true })
export const saveSpec = (featureId: number | string, body: { content: string; system_requirement_id?: number }) =>
  api.put(`/features/${featureId}/spec`, body)
export const savePlan = (featureId: number | string, body: { content: string; system_requirement_id?: number }) =>
  api.put(`/features/${featureId}/plan`, body)

// ---------- system requirements (§9.3) ----------
export const listFeatureSysreqs = (featureId: number | string) =>
  api.get(`/features/${featureId}/system-requirements`, { _silent: true })
export const createSysreq = (featureId: number | string, body: any) =>
  api.post(`/features/${featureId}/system-requirements`, body)
export const updateSysreq = (id: number | string, body: any) => api.put(`/system-requirements/${id}`, body)
export const deleteSysreq = (id: number | string) => api.delete(`/system-requirements/${id}`)
export const completeSysreq = (id: number) => api.post(`/system-requirements/${id}/complete`)
// Endpoint spelling follows the backend's actual route (the /generate-defaults subpath, not the spec's colon form)
export const generateDefaultSysreqs = (featureId: number | string) =>
  api.post(`/features/${featureId}/system-requirements/generate-defaults`)

// ---------- releases ----------
export const updateRelease = (id: number | string, body: any) => api.put(`/releases/${id}`, body)
export const archiveRelease = (id: number | string) => api.post(`/releases/${id}/archive`)

// ---------- test cases ----------
export const updateTestCaseResult = (id: number | string, row: any) => api.put(`/test-cases/${id}`, row)

// ---------- impact graph / link chain ----------
export const graphImpact = (entityType: string, entityId: number, depth: number) =>
  api.get('/graph/impact', { params: { entity_type: entityType, entity_id: entityId, depth } })
export const listSprints = () => api.get('/sprints', { _skipProject: true, _silent: true })
// _skipProject is the point of this helper (attach/declaration dropdowns and the link area need the
// full list, §4.1 exception hatch); silent=true marks page-load reads whose failures degrade the
// link area instead of toasting (mirrors getPipeline(id, silent) in pipelines.ts).
export const listReposForLink = (silent = false) =>
  api.get('/repos', { _skipProject: true, ...(silent ? { _silent: true } : {}) })
