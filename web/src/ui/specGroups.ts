// Spec shard grouping (materials-to-specs v2 §9.4 b/§9.8): the backend GET /features/:id/specs
// stays a flat list (rows carry system_requirement_id / repo_id / repo_name / title,
// 0/NULL = the feature-level full legacy row from before sharding); grouping of the response is filled in by the frontend — this module unifies
// grouping and group-header copy, reused by the FeatureDetail Spec tab and the PipelinesNew wizard.
import { SPEC_LEGACY_GROUP_LABEL } from './labels'

export interface SpecVerRow {
  version: number
  content: string
  frozen: boolean
  created_at?: string
  system_requirement_id?: number | null
  repo_id?: number | null
  repo_name?: string | null
  title?: string | null
}

export interface SpecGroup {
  /** System-requirement id; 0 = the legacy full group (rows whose system_requirement_id is 0/NULL) */
  srId: number
  repoId: number
  repoName: string
  title: string
  versions: SpecVerRow[]
}

// groupSpecVersions groups rows by their system_requirement_id, preserving backend return order
// (ORDER BY system_requirement_id, version DESC: newest version first within a group).
export function groupSpecVersions(rows: SpecVerRow[] | null | undefined): SpecGroup[] {
  const groups: SpecGroup[] = []
  const idx = new Map<number, number>()
  for (const v of rows || []) {
    const srId = Number(v.system_requirement_id) || 0
    if (!idx.has(srId)) {
      idx.set(srId, groups.length)
      groups.push({
        srId,
        repoId: Number(v.repo_id) || 0,
        repoName: v.repo_name || '',
        title: v.title || '',
        versions: [],
      })
    }
    groups[idx.get(srId)!].versions.push(v)
  }
  return groups
}

// specGroupLabel group header: repo name + system-requirement title; the legacy group uses unified terminology.
export function specGroupLabel(g: SpecGroup): string {
  return g.srId > 0
    ? `${g.repoName || `repo#${g.repoId}`} · ${g.title || `SR${g.srId}`}`
    : SPEC_LEGACY_GROUP_LABEL
}
