// Defect draft API. Phase 0 review runs only write drafts; a human confirms
// or rejects each one. Confirm is the sole path that creates a formal defect.
// Bodies pass through backend snake_case as-is (same convention as defects.ts).
import { api } from './http'

export interface DefectEvidenceItem {
  file_line: string // repo-relative path:line
  rule_id: string
  snippet: string
}

export interface DefectDraft {
  id: number
  review_run_id: number
  pipeline_id: number
  repo_id: number
  feature_id: number
  base_sha: string
  head_sha: string
  title: string
  severity: string // blocker | major | minor
  description: string
  evidence: string // JSON array of DefectEvidenceItem
  status: string // draft | confirmed | rejected
  confirmed_by: string
  defect_id: number
  created_at: string
  updated_at: string
}

export interface DefectDraftFilters {
  status?: string
  review_run_id?: number
  pipeline_id?: number
}

export const listDefectDrafts = (filters: DefectDraftFilters = {}) =>
  api.get('/defect-drafts', { params: { ...filters }, _silent: true })

export const confirmDefectDraft = (id: number) =>
  api.post(`/defect-drafts/${id}/confirm`, {})

export const rejectDefectDraft = (id: number) =>
  api.post(`/defect-drafts/${id}/reject`, {})

/** Decode the evidence JSON column. Malformed or non-array values read []. */
export function parseEvidence(raw: string): DefectEvidenceItem[] {
  if (!raw) return []
  try {
    const v: unknown = JSON.parse(raw)
    if (!Array.isArray(v)) return []
    return v
      .filter((i): i is Record<string, unknown> => !!i && typeof i === 'object')
      .map((i) => ({
        file_line: typeof i.file_line === 'string' ? i.file_line : '',
        rule_id: typeof i.rule_id === 'string' ? i.rule_id : '',
        snippet: typeof i.snippet === 'string' ? i.snippet : '',
      }))
      .filter((i) => i.file_line.trim() !== '')
  } catch {
    return []
  }
}
