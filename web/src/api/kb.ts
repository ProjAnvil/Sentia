// KB client for the kbcli-backed endpoints (S2). All calls ride the shared api
// instance so the response envelope is unwrapped once and error codes map to
// i18n the same way as every other Sentia endpoint.
import { api } from './http'

export interface KBDiscoverCandidate {
  path: string
  source: 'home' | 'storage'
}

export interface KBDiscoverResponse {
  candidates: KBDiscoverCandidate[]
}

export interface SCVRepo {
  name: string
  path: string
  head: string
  added: boolean
}

export interface SCVSource {
  home: string
  analysis: string
  repos_dir: string
  repos: SCVRepo[]
}

export interface SCVResponse extends SCVSource {
  sources: SCVSource[]
}

export interface KBBase {
  id: number
  project_id: number
  index_id: number
  name: string
  origin: string
  root: string
  added_by: number
  added_at: string
  // The docs pseudo-base carries no KBBase row: its negative id, kind and
  // index status are supplied by GET /kb/bases so the UI can address it.
  kind?: string
  status?: string
}

export interface KBStatusView {
  kb: string
  status: string
  chunks: number
  built_at: string
  changed_files: number
  last_error?: string
  material_hash?: string
  indexed_hash?: string
  hash_mismatch: boolean
}

export interface KBStatusResponse {
  statuses: KBStatusView[]
  interval_minutes: number
}

export interface KBVerifyResponse {
  statuses: KBStatusView[]
}

export interface KBRebuildResult {
  accepted: boolean
  kb_id: number
}

export interface KBSyncResult {
  Changes: number
  Updates: number
  NeedsRebuild: number
  Files: number
  Duration: number
}

export interface KBMaterializeResult {
  features: number
  files: number
}

export interface AddKBBaseInput {
  project_id: number
  name: string
  root: string
  origin?: string
}

// S4.4 — catalog-driven settings schema. Every field/option comes from the
// engine catalog on the server; the client only renders the three value sources.
export interface KBSettingView {
  key: string
  group: string
  kind: string
  min: number
  max: number
  step: number
  options: string[]
  index_affecting: boolean
  default: string
  system_default: string
  project_override: string
  effective: string
  locked_reason: string
}

export interface KBLockView {
  reason: string
  setting: string
  managed_by: string
}

export interface KBConfigSchema {
  project_id: number
  settings: KBSettingView[]
  locks: KBLockView[]
}

export const getKBConfigSchema = (projectId: number) =>
  api.get<KBConfigSchema>('/kb/config/schema', { params: { project_id: projectId } })

// Project override writes are gated by kb:write on the server. An empty value
// clears that key's override, which the store treats as a delete.
export const setKBConfigOverrides = (projectId: number, values: Record<string, string>) =>
  api.put<{ project_id: number; keys: number }>('/kb/config/overrides', { project_id: projectId, values })

export const discoverKBs = () => api.get<KBDiscoverResponse>('/kb/discover')

// Project-scoped base list and first full build (S4.3): listing is a read,
// indexing is a manual write that shares the rebuild writer on the server.
export const listKBBases = (projectId: number) =>
  api.get<KBBase[]>('/kb/bases', { params: { project_id: projectId } })

export const indexKB = (projectId: number, kbId: number) =>
  api.post<KBRebuildResult>('/kb/index', { project_id: projectId, kb_id: kbId })


export const listSCVRepos = () => api.get<SCVResponse>('/repos/scv')

export const addKBBase = (input: AddKBBaseInput) => api.post<KBBase>('/kb/bases', input)

// Standalone creation: the server allocates a fresh directory under the
// project's KB root, so no code repo or pre-existing path is required.
export const createKBBase = (projectId: number, name: string) =>
  api.post<KBBase>('/kb/bases/create', { project_id: projectId, name })

export const removeKBBase = (id: number) => api.delete<{ ok: boolean }>(`/kb/bases/${id}`)

export const rebuildKB = (projectId: number, kbId: number) =>
  api.post<KBRebuildResult>('/kb/rebuild', { project_id: projectId, kb_id: kbId })

export const getKBStatus = (projectId: number) =>
  api.get<KBStatusResponse>('/kb/status', { params: { project_id: projectId } })

export const syncKB = (projectId: number) =>
  api.post<KBSyncResult>('/kb/sync', { project_id: projectId })

export const setKBSchedule = (projectId: number, minutes: number) =>
  api.put('/kb/schedule', { project_id: projectId, minutes })

export const verifyKB = (projectId: number) =>
  api.post<KBVerifyResponse>('/kb/verify', { project_id: projectId })

export const materializeKB = (projectId: number) =>
  api.post<KBMaterializeResult>('/kb/materialize', { project_id: projectId })

// kbcli v0.6 model provisioning: GET is always 200 with one kind's slot
// state, POST starts one background download. Embedder refs are org/name Hub
// ids or local dirs; reranker refs are a bare cross-encoder name or org/name.
export type KBModelKind = 'embedder' | 'reranker'

export interface KBModelSlot {
  kind?: KBModelKind
  state: 'idle' | 'downloading' | 'done' | 'failed'
  model: string
  dir?: string
  bytes: number
  total?: number
  percent?: number
  phase?: string
  file?: string
  files_done?: number
  files_total?: number
  error?: { code: string; message: string }
}

export interface KBModelQuery {
  kind: KBModelKind
  projectId?: number
  model?: string
  dir?: string
}

export interface KBModelEnsureInput extends KBModelQuery {
  model: string
}

export interface KBModelEnsureResult {
  accepted: boolean
  kind: KBModelKind
  model: string
  dir: string
}

export const getKBModelSlot = ({ kind, projectId, model, dir }: KBModelQuery) =>
  api.get<KBModelSlot>('/kb/models', {
    params: { kind, project_id: projectId || undefined, model, dir },
    _silent: true,
  })

export const ensureKBModel = ({ kind, model, dir, projectId }: KBModelEnsureInput) =>
  api.post<KBModelEnsureResult>('/kb/models', {
    kind,
    model,
    dir,
    project_id: projectId || undefined,
  })

// kbcli v0.7.0 remote models: the settings catalog has no base URL or API key
// fields, so the host stores them and injects them into engine.Options and
// QueryOptions. The GET view never carries a key, only api_key_set.
export interface KBRemoteEmbedConfig {
  enabled: boolean
  base_url: string
  model: string
  dim: number
  domain: string
  dialect: string
  query_prefix: string
  document_prefix: string
  max_tokens: number
  timeout_seconds: number
  api_key_set: boolean
}

export interface KBRemoteRerankConfig {
  enabled: boolean
  base_url: string
  model: string
  dialect: string
  timeout_seconds: number
  api_key_set: boolean
}

export interface KBRemoteModelsView {
  embed: KBRemoteEmbedConfig
  rerank: KBRemoteRerankConfig
  embed_dialects: string[]
  rerank_dialects: string[]
}

export interface KBRemoteModelsInput {
  embed: KBRemoteEmbedConfig
  rerank: KBRemoteRerankConfig
  embed_api_key?: string
  rerank_api_key?: string
}

export interface KBRemoteProbeResult {
  ok: boolean
  kind: 'embed' | 'rerank'
  dim: number
  samples: number
  latency_ms: number
}

export const getKBRemoteModels = () =>
  api.get<KBRemoteModelsView>('/kb/remote/models')

export const putKBRemoteModels = (input: KBRemoteModelsInput) =>
  api.put<KBRemoteModelsView>('/kb/remote/models', input)

export const probeKBRemoteModel = (kind: 'embed' | 'rerank') =>
  api.post<KBRemoteProbeResult>('/kb/remote/probe', { kind })
