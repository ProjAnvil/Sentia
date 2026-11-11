// 分组挂靠对称差回写（P1-2 §A1）：吸收 APIs.vue 内两份实现
// （saveGroupAttach 对称差 / attachNewGroup 纯追加），语义不变：
//   全量映射 M = GET /repo-groups；受影响 repo = { r : G ∈ M[r] } Δ S
//   对每个受影响 r 全量回写 ids = G ∈ M[r] ? M[r]\{G} : M[r]∪{G}，绝不丢其他分组。
// 逐 repo PUT，失败即停不回滚（modal 留开可基于最新映射重试续传）。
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

// 保存分组 G 的挂靠勾选（选集 S）。onProgress(done, total) 在每个 PUT 后回调
// （done 从 0 起，total = 受影响 repo 数）。中途失败返回 { ok:false, done }。
export async function saveGroupAttach(
  gid: number,
  selectedIds: number[],
  opts?: { onProgress?: (done: number, total: number) => void },
): Promise<{ ok: boolean; done: number }> {
  const byRepo = await fetchByRepo()
  const affected: number[] = []
  for (const [rid, gids] of byRepo) {
    if (gids.includes(gid) && !selectedIds.includes(rid)) affected.push(rid) // 原挂但不选 → 解绑
  }
  for (const rid of selectedIds) {
    if (!(byRepo.get(rid) || []).includes(gid)) affected.push(rid) // 新选但原不挂 → 挂上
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

// 新建分组后的挂靠：对每个勾选 repo「GET 当前分组 → 追加新组 → PUT 全量回写」
// （新组原无挂靠，退化为纯追加）。返回成功写入的 repo 数；中途失败返回 null。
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
