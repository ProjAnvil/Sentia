// Shared view types for the /apis page tree (apis-redesign 2026-11-13 §A.3).
// Kept in one small module so the split components (GroupAside/ApiTable/modals)
// share a single definition instead of duplicating interfaces per file.
import type { ParamRow } from '../../ui/knotSchema'

export interface ApiItem {
  id: number
  groupId: number
  name: string
  endpoint: string
  method: string
  type: 'HTTP' | 'RPC'
  note: string | null
  parameters?: ParamRow[]
  group?: { id: number; name: string }
}

export interface ApiGroup {
  id: number
  name: string
  apis: ApiItem[]
}

export interface RepoItem {
  id: number
  name: string
}

export interface RepoGroupLink {
  repo_id: number
  group_id: number
}
