// Pipeline-domain api (SPEC-AE T11): response bodies pass through backend snake_case as-is, no mapping.
import type { AxiosRequestConfig } from 'axios'
import { api } from './http'

export interface Pipeline {
  id: number; key?: string; feature_id: number; repo_id: number; branch_name: string;
  status: string; stage: string; spec_version: number; executor: string; created_by: string;
  error: string; pushed: boolean; test_summary?: { passed: number; failed: number }; created_at: string
  // computed list columns (implementation runs page, 2026-11-22)
  repo_name?: string; feature_title?: string; feature_key?: string; sr_title?: string; sr_key?: string
  base_branch?: string; system_requirement_id?: number; diff_stat?: string; finished_at?: string
}

// opts passthrough (batch3 task E): the feature-detail executions tab polls with
// { _silent, _skipProject } markers (client-side feature filter, no project scoping),
// while one-off callers keep listPipelines() source-compatible — mirrors the
// getPipeline(id, silent) precedent of extending without breaking existing callers.
export const listPipelines = (opts?: AxiosRequestConfig) => api.get('/pipelines', opts)
// §9.4 g: system_requirement_id is optional (shard reference); when referencing a shard, spec_version may be omitted
// (the backend takes the shard's latest final version — docs-unification 2026-11-20); required on the legacy full-document path.
export const createPipeline = (b: {
  feature_id: number
  repo_id: number
  base_branch: string
  executor: string
  spec_version?: number
  system_requirement_id?: number
}) => api.post('/pipelines', b)
// silent=true is reused by the detail page's 5s polling: failures don't toast (_silent, see http.ts); the page sets its own "connection lost" state.
export const getPipeline = (id: number | string, silent = false) =>
  api.get(`/pipelines/${id}`, silent ? { _silent: true } : undefined)
export const pipelineLogs = (id: number | string, after: number, silent = false) =>
  api.get(`/pipelines/${id}/logs`, { params: { after }, ...(silent ? { _silent: true } : {}) })
export const pipelineAction = (id: number | string, action: string) => api.post(`/pipelines/${id}/actions`, { action })
export const reviewPipeline = (id: number | string, approve: boolean, comment: string) => api.post(`/pipelines/${id}/review`, { approve, comment })
export const pipelineDiff = (id: number | string) => api.get(`/pipelines/${id}/diff`)
// Implementation workbench (2026-11-22): live file list (worktree numstat while it
// exists, persisted diff_stat after archival) + per-file old/new content for the
// line-level diff viewer.
export interface PipelineFile { path: string; add: number; del: number }
export const pipelineFiles = (id: number | string, silent = false) =>
  api.get(`/pipelines/${id}/files`, silent ? { _silent: true } : undefined)
export interface PipelineFileBody {
  path: string; status: 'A' | 'M' | 'D' | ''; old: string; new: string
  add: number; del: number; binary: boolean; truncated: boolean; unavailable: boolean
}
export const pipelineFile = (id: number | string, path: string, silent = false) =>
  api.get(`/pipelines/${id}/file`, { params: { path }, ...(silent ? { _silent: true } : {}) })
export const backfillPipeline = (id: number | string) => api.post(`/pipelines/${id}/backfill`)
export const executors = () => api.get('/agent/executors')
