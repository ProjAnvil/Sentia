// spec 分片分组（物料关联规格 v2 §9.4 b/§9.8）：后端 GET /features/:id/specs
// 保持平铺列表（行含 system_requirement_id / repo_id / repo_name / title，
// 0/NULL = 分片前的 feature 级全量 legacy 行），响应分组由前端补齐——本模块统一
// 分组与分组头文案，供 FeatureDetail Spec tab 与 PipelinesNew 向导复用。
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
  /** 系统需求 id；0 = legacy 全量组（system_requirement_id 为 0/NULL 的行） */
  srId: number
  repoId: number
  repoName: string
  title: string
  versions: SpecVerRow[]
}

// groupSpecVersions 按行内 system_requirement_id 分组，保持后端返回顺序
// （ORDER BY system_requirement_id, version DESC：组内最新版在前）。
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

// specGroupLabel 分组头：repo 名 + 系统需求标题；legacy 组用统一术语。
export function specGroupLabel(g: SpecGroup): string {
  return g.srId > 0
    ? `${g.repoName || `repo#${g.repoId}`} · ${g.title || `SR${g.srId}`}`
    : SPEC_LEGACY_GROUP_LABEL
}
