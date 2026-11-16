// Group-attach symmetric-difference write-back (P1-2 §A1), batch transport
// (platform hardening T5): absorbs two implementations from APIs.vue
// (saveGroupAttach symmetric difference / attachNewGroup pure append).
//   full mapping M = GET /repo-groups; affected repos = { r : G ∈ M[r] } Δ S
//   for each affected r, change = full ids = G ∈ M[r] ? M[r]\{G} : M[r]∪{G}; never drops other groups.
// The per-repo PUT loop collapsed into ONE PUT /repos/groups-batch — the server
// applies the same per-repo full write-backs in a single transaction, so a
// failure is all-or-nothing (no mid-way partial state to resume from; retry
// re-runs the same symmetric difference against the latest mapping).
import { api } from '../api/http'

interface RepoGroupLink {
  repo_id: number
  group_id: number
}

// One element of the batch payload: the full desired group ids for a repo.
interface RepoGroupsChange {
  repo_id: number
  group_ids: number[]
}

async function fetchByRepo(): Promise<Map<number, number[]>> {
  const { data } = await api.get('/repo-groups')
  const byRepo = new Map<number, number[]>()
  for (const l of (data || []) as RepoGroupLink[]) {
    byRepo.set(l.repo_id, [...(byRepo.get(l.repo_id) || []), l.group_id])
  }
  return byRepo
}

// Save group G's attach checkboxes (selection S). onProgress(done, total) fires
// before and after the single batch request (total = number of changed repos;
// the server writes them in one transaction, so there is no mid-way progress).
// Failure returns { ok:false, done:0 } — nothing was written.
export async function saveGroupAttach(
  gid: number,
  selectedIds: number[],
  opts?: { onProgress?: (done: number, total: number) => void },
): Promise<{ ok: boolean; done: number }> {
  const byRepo = await fetchByRepo()
  const changes: RepoGroupsChange[] = []
  for (const [rid, gids] of byRepo) {
    if (gids.includes(gid) && !selectedIds.includes(rid)) {
      changes.push({ repo_id: rid, group_ids: gids.filter((x) => x !== gid) }) // was attached but unchecked → detach
    }
  }
  for (const rid of selectedIds) {
    if (!(byRepo.get(rid) || []).includes(gid)) {
      changes.push({ repo_id: rid, group_ids: [...(byRepo.get(rid) || []), gid] }) // newly checked but not attached → attach
    }
  }
  const total = changes.length
  opts?.onProgress?.(0, total)
  if (total === 0) return { ok: true, done: 0 }
  try {
    await api.put('/repos/groups-batch', { changes })
  } catch {
    return { ok: false, done: 0 }
  }
  opts?.onProgress?.(total, total)
  return { ok: true, done: total }
}

// Attaching after creating a new group: one mapping fetch replaces the per-repo
// GETs, then ONE batch PUT appends the new group to each picked repo's current
// groups (the new group had no attachments, so it degrades to a pure append —
// repos somehow already carrying the gid keep their ids unchanged, idempotent
// like the old per-repo write). Returns the count of repos written; failure
// (mapping fetch or PUT) returns null.
export async function attachNewGroup(gid: number, repoIds: number[]): Promise<number | null> {
  try {
    const byRepo = await fetchByRepo()
    const changes = repoIds.map((rid) => {
      const cur = byRepo.get(rid) || []
      return { repo_id: rid, group_ids: cur.includes(gid) ? cur : [...cur, gid] }
    })
    if (changes.length) await api.put('/repos/groups-batch', { changes })
    return changes.length
  } catch {
    return null
  }
}
