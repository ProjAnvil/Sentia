// Spec shard grouping (materials-to-specs v2 §9.4 b/§9.8): the backend GET /features/:id/specs
// stays a flat list (rows carry system_requirement_id / repo_id / repo_name / title — every row
// hangs on exactly one system-requirement shard); grouping of the response is filled in by the
// frontend — this module unifies grouping and group-header copy, reused by the FeatureDetail
// Spec tab and the PipelinesNew wizard.
export interface SpecVerRow {
  version: number
  content: string
  status: string // 'reviewing' | 'final' (docs-unification 2026-11-20: two doc statuses, humans flip reviewing→final)
  created_at?: string
  system_requirement_id: number
  repo_id?: number | null
  repo_name?: string | null
  title?: string | null
}

export interface SpecGroup {
  /** System-requirement id (every spec row hangs on a shard) */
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

// specGroupLabel group header: repo name + system-requirement title.
export function specGroupLabel(g: SpecGroup): string {
  return `${g.repoName || `repo#${g.repoId}`} · ${g.title || `SR${g.srId}`}`
}
