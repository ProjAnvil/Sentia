// Group-attach symmetric-difference write-back (P1-2 §A1): absorbs two implementations from APIs.vue
// (saveGroupAttach symmetric difference / attachNewGroup pure append), semantics unchanged:
//   full mapping M = GET /repo-groups; affected repos = { r : G ∈ M[r] } Δ S
//   for each affected r, write back the full ids = G ∈ M[r] ? M[r]\{G} : M[r]∪{G}; never drops other groups.
// One PUT per repo; stop on failure without rollback (the modal stays open so a retry can resume from the latest mapping).
import { api } from '../api/http'

interface RepoGroupLink {
  repo_id: number
  group_id: number
}

async function fetchByRepo(): Promise<Map<number, number[]>> {
  const { data } = await api.get('/repo-groups')
  const byRepo = new Map<number, number[]>()
  for (const l of (data || []) as RepoGroupLink[]) {
    byRepo.set(l.repo_id, [...(byRepo.get(l.repo_id) || []), l.group_id])
  }
  return byRepo
}

// Save group G's attach checkboxes (selection S). onProgress(done, total) fires after each PUT
// (done starts at 0, total = number of affected repos). Mid-way failure returns { ok:false, done }.
export async function saveGroupAttach(
  gid: number,
  selectedIds: number[],
  opts?: { onProgress?: (done: number, total: number) => void },
): Promise<{ ok: boolean; done: number }> {
  const byRepo = await fetchByRepo()
  const affected: number[] = []
  for (const [rid, gids] of byRepo) {
    if (gids.includes(gid) && !selectedIds.includes(rid)) affected.push(rid) // was attached but unchecked → detach
  }
  for (const rid of selectedIds) {
    if (!(byRepo.get(rid) || []).includes(gid)) affected.push(rid) // newly checked but not attached → attach
  }
  const total = affected.length
  let done = 0
  opts?.onProgress?.(done, total)
  for (const rid of affected) {
    const cur = byRepo.get(rid) || []
    const ids = cur.includes(gid) ? cur.filter((x) => x !== gid) : [...cur, gid]
    try {
      await api.put(`/repos/${rid}/groups`, { groupIds: ids })
    } catch {
      return { ok: false, done }
    }
    done++
    opts?.onProgress?.(done, total)
  }
  return { ok: true, done }
}

// Attaching after creating a new group: for each checked repo "GET current groups → append the new group → PUT full write-back"
// (the new group had no attachments, so it degrades to a pure append). Returns the count of repos written; mid-way failure returns null.
export async function attachNewGroup(gid: number, repoIds: number[]): Promise<number | null> {
  let n = 0
  for (const rid of repoIds) {
    try {
      const cur: number[] = (await api.get(`/repos/${rid}/groups`)).data.groupIds || []
      await api.put(`/repos/${rid}/groups`, { groupIds: cur.includes(gid) ? cur : [...cur, gid] })
      n++
    } catch {
      return null
    }
  }
  return n
}
